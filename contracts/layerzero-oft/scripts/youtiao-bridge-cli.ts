import {
    fetchAddressLookupTable,
    fetchMint,
    fetchToken,
    findAssociatedTokenPda,
    mplToolbox,
    setComputeUnitLimit,
    setComputeUnitPrice,
} from '@metaplex-foundation/mpl-toolbox'
import { createSignerFromKeypair, publicKey, signerIdentity, transactionBuilder } from '@metaplex-foundation/umi'
import { createUmi } from '@metaplex-foundation/umi-bundle-defaults'
import { fromWeb3JsPublicKey } from '@metaplex-foundation/umi-web3js-adapters'
import { TOKEN_PROGRAM_ID } from '@solana/spl-token'
import { Connection, Keypair, PublicKey } from '@solana/web3.js'
import bs58 from 'bs58'
import { BigNumber, Contract, Wallet, ethers } from 'ethers'

import { ChainType, EndpointId, endpointIdToChainType } from '@layerzerolabs/lz-definitions'
import { addressToBytes32 } from '@layerzerolabs/lz-v2-utilities'
import { oft } from '@layerzerolabs/oft-v2-solana-sdk'

import oftArtifact from '../artifacts/contracts/MyOFT.sol/YoutiaoTestnetUSDT.json'

type BridgeAction = 'quote' | 'send' | 'balance' | 'faucet'

type BridgeInput = {
    action: BridgeAction
    sourceChain: 'EVM' | 'TRON' | 'SOLANA'
    sourceEid: EndpointId
    destinationEid?: EndpointId
    sourceRpcUrl: string
    oftAddress: string
    oftProgramId?: string
    tokenMint?: string
    tokenProgram?: string
    destinationAddress?: string
    amount?: string
    minAmount?: string
}

const RESULT_PREFIX = 'YOUTIAO_BRIDGE_RESULT='
const DEFAULT_TRON_FEE_LIMIT_SUN = 1_000_000_000
const MAX_SAFE_INTEGER_BIG_NUMBER = BigNumber.from('9007199254740991')
const TRON_RECEIPT_POLL_INTERVAL_MS = 2_000
const TRON_RECEIPT_TIMEOUT_MS = 120_000
const SOLANA_DEVNET_LOOKUP_TABLE = publicKey('9thqPdbR27A1yLWw2spwJLySemiGMXxPnEvfmXVk4KuK')
const artifact = oftArtifact as { abi: any[] }

interface TronTransactionInfo {
    id?: string
    result?: string
    receipt?: {
        result?: string
    }
    resMessage?: string
    log?: Array<{
        address?: string
        data?: string
        topics?: string[]
    }>
}

interface TronTriggerResult {
    result?: {
        result?: boolean
        message?: string
    }
    transaction?: Record<string, unknown>
}

interface TronBroadcastResult {
    result?: boolean
    code?: string
    message?: string
    txid?: string
    transaction?: {
        txID?: string
    }
}

interface TronWebLike {
    address: {
        fromHex(address: string): string
    }
    defaultAddress: {
        base58: string
    }
    transactionBuilder: {
        triggerSmartContract(
            contractAddress: string,
            functionSelector: string,
            options: Record<string, unknown>,
            parameters: unknown[],
            issuerAddress: string
        ): Promise<TronTriggerResult>
    }
    trx: {
        sign(transaction: Record<string, unknown>, privateKey: string): Promise<Record<string, unknown>>
        sendRawTransaction(transaction: Record<string, unknown>): Promise<TronBroadcastResult>
        getTransactionInfo(transactionId: string): Promise<TronTransactionInfo>
    }
}

type TronWebConstructor = new (options: { fullHost: string; privateKey: string }) => TronWebLike

function cleanPrivateKey() {
    const privateKey = process.env.BRIDGE_PRIVATE_KEY?.trim()
    if (!privateKey) {
        throw new Error('BRIDGE_PRIVATE_KEY is required for this action')
    }
    return privateKey
}

function resolveTronWeb(): TronWebConstructor {
    const imported = require('tronweb') as TronWebConstructor | { default: TronWebConstructor }
    return typeof imported === 'function' ? imported : imported.default
}

function tronFullHost(rpcUrl: string) {
    const normalized = rpcUrl.replace(/\/+$/, '')
    return normalized.endsWith('/jsonrpc') ? normalized.slice(0, -'/jsonrpc'.length) : normalized
}

function evmToTronAddress(tronWeb: TronWebLike, evmAddress: string) {
    const normalized = evmAddress.replace(/^0x/, '')
    if (!/^[0-9a-fA-F]{40}$/.test(normalized)) {
        throw new Error('invalid Tron contract address')
    }
    return tronWeb.address.fromHex(`41${normalized}`)
}

function decodeNodeMessage(message?: string) {
    if (!message) {
        return undefined
    }
    try {
        return Buffer.from(message, 'hex').toString('utf8')
    } catch {
        return message
    }
}

function delay(milliseconds: number) {
    return new Promise<void>((resolve) => {
        setTimeout(resolve, milliseconds)
    })
}

async function waitForTronReceipt(tronWeb: TronWebLike, transactionId: string) {
    const deadline = Date.now() + TRON_RECEIPT_TIMEOUT_MS
    while (Date.now() < deadline) {
        const receipt = await tronWeb.trx.getTransactionInfo(transactionId)
        if (receipt.id) {
            return receipt
        }
        await delay(TRON_RECEIPT_POLL_INTERVAL_MS)
    }
    throw new Error(`timed out waiting for Tron transaction ${transactionId}`)
}

function solanaPrivateKey(privateKeyMaterial: string) {
    if (!privateKeyMaterial.startsWith('ed25519-pkcs8:')) {
        throw new Error('unsupported Solana custodial private key format')
    }
    const der = Buffer.from(privateKeyMaterial.slice('ed25519-pkcs8:'.length), 'base64')
    if (der.length < 32) {
        throw new Error('invalid Solana PKCS#8 private key')
    }
    const keypair = Keypair.fromSeed(Uint8Array.from(der.subarray(der.length - 32)))
    return bs58.encode(keypair.secretKey)
}

function parseDecimalToUnits(amount: string, decimals: number) {
    const [whole, fraction = ''] = amount.split('.')
    const wholeUnits = BigInt(whole) * 10n ** BigInt(decimals)
    const normalizedFraction = fraction.padEnd(decimals, '0').slice(0, decimals)
    return wholeUnits + BigInt(normalizedFraction || '0')
}

function createSolanaContext(sourceRpcUrl: string) {
    const secretKey = bs58.decode(solanaPrivateKey(cleanPrivateKey()))
    const keypair = Keypair.fromSecretKey(secretKey)
    const connection = new Connection(sourceRpcUrl, 'confirmed')
    const umi = createUmi(sourceRpcUrl).use(mplToolbox())
    const umiKeypair = umi.eddsa.createKeypairFromSecretKey(keypair.secretKey)
    const signer = createSignerFromKeypair(umi, umiKeypair)
    umi.use(signerIdentity(signer))
    return { connection, umi, signer }
}

function tronAddressBytes(address: string) {
    const decoded = bs58.decode(address)
    if (decoded.length !== 25 || decoded[0] !== 0x41) {
        throw new Error('invalid Tron destination address')
    }
    return decoded.subarray(1, 21)
}

function destinationBytes32(eid: EndpointId, address: string) {
    const chainType = endpointIdToChainType(eid)
    if (chainType === ChainType.SOLANA) {
        const decoded = bs58.decode(address)
        if (decoded.length !== 32) {
            throw new Error('invalid Solana destination address')
        }
        return `0x${Buffer.from(decoded).toString('hex')}`
    }
    if (eid === EndpointId.TRON_V2_TESTNET || address.startsWith('T')) {
        return ethers.utils.hexZeroPad(`0x${Buffer.from(tronAddressBytes(address)).toString('hex')}`, 32)
    }
    return ethers.utils.hexZeroPad(ethers.utils.getAddress(address), 32)
}

function requireSendFields(input: BridgeInput) {
    if (!input.destinationEid || !input.destinationAddress || !input.amount) {
        throw new Error('destinationEid, destinationAddress, and amount are required')
    }
}

function evmContract(input: BridgeInput, withSigner: boolean) {
    const provider = new ethers.providers.JsonRpcProvider(input.sourceRpcUrl)
    if (!withSigner) {
        return { provider, contract: new Contract(input.oftAddress, artifact.abi, provider), signer: null }
    }
    const rawPrivateKey = cleanPrivateKey()
    const privateKey = rawPrivateKey.startsWith('0x') ? rawPrivateKey : `0x${rawPrivateKey}`
    const signer = new Wallet(privateKey, provider)
    return { provider, contract: new Contract(input.oftAddress, artifact.abi, signer), signer }
}

async function evmQuote(input: BridgeInput, withSigner: boolean) {
    requireSendFields(input)
    const { provider, contract, signer } = evmContract(input, withSigner)
    const decimals: number = await contract.decimals()
    const amount = ethers.utils.parseUnits(input.amount!, decimals)
    const minAmount = ethers.utils.parseUnits(input.minAmount ?? input.amount!, decimals)
    const sendParam = {
        dstEid: input.destinationEid,
        to: destinationBytes32(input.destinationEid!, input.destinationAddress!),
        amountLD: amount,
        minAmountLD: minAmount,
        extraOptions: '0x',
        composeMsg: '0x',
        oftCmd: '0x',
    }
    const fee = await contract.quoteSend(sendParam, false)
    const account = signer?.address
    const tokenBalance = account ? await contract.balanceOf(account) : BigNumber.from(0)
    const nativeBalance = account ? await provider.getBalance(account) : BigNumber.from(0)
    return {
        decimals,
        amountLD: amount.toString(),
        minAmountLD: minAmount.toString(),
        nativeFee: fee.nativeFee.toString(),
        lzTokenFee: fee.lzTokenFee.toString(),
        tokenBalance: tokenBalance.toString(),
        nativeBalance: nativeBalance.toString(),
        account,
        sendParam,
        fee,
        contract,
        signer,
    }
}

async function quoteSolana(input: BridgeInput) {
    requireSendFields(input)
    if (!input.oftProgramId) {
        throw new Error('oftProgramId is required for Solana')
    }
    const { connection, umi, signer } = createSolanaContext(input.sourceRpcUrl)
    const programId = publicKey(input.oftProgramId)
    const storePda = publicKey(input.oftAddress)
    const oftStore = await oft.accounts.fetchOFTStore(umi, storePda)
    const mint = new PublicKey(oftStore.tokenMint)
    const escrow = new PublicKey(oftStore.tokenEscrow)
    const tokenProgramId = input.tokenProgram
        ? publicKey(input.tokenProgram)
        : fromWeb3JsPublicKey(TOKEN_PROGRAM_ID)
    const tokenAccount = findAssociatedTokenPda(umi, {
        mint: fromWeb3JsPublicKey(mint),
        owner: signer.publicKey,
        tokenProgramId,
    })
    const mintInfo = await fetchMint(umi, fromWeb3JsPublicKey(mint))
    const amount = parseDecimalToUnits(input.amount!, mintInfo.decimals)
    const minAmount = parseDecimalToUnits(input.minAmount ?? input.amount!, mintInfo.decimals)
    let tokenBalance = 0n
    try {
        tokenBalance = (await fetchToken(umi, tokenAccount)).amount
    } catch {
        tokenBalance = 0n
    }
    const quote = await oft.quote(
        umi.rpc,
        {
            payer: signer.publicKey,
            tokenMint: fromWeb3JsPublicKey(mint),
            tokenEscrow: fromWeb3JsPublicKey(escrow),
        },
        {
            payInLzToken: false,
            dstEid: input.destinationEid!,
            to: Uint8Array.from(
                Buffer.from(addressToBytes32(destinationBytes32(input.destinationEid!, input.destinationAddress!)))
            ),
            amountLd: amount,
            minAmountLd: minAmount,
        },
        { oft: programId },
        [],
        [SOLANA_DEVNET_LOOKUP_TABLE]
    )
    const nativeBalance = await connection.getBalance(new PublicKey(signer.publicKey))
    return {
        decimals: mintInfo.decimals,
        amountLD: amount.toString(),
        minAmountLD: minAmount.toString(),
        nativeFee: quote.nativeFee.toString(),
        lzTokenFee: '0',
        tokenBalance: tokenBalance.toString(),
        nativeBalance: String(nativeBalance),
        account: signer.publicKey.toString(),
    }
}

async function sendSolanaBridge(input: BridgeInput) {
    requireSendFields(input)
    if (!input.oftProgramId) {
        throw new Error('oftProgramId is required for Solana')
    }

    const { umi, signer } = createSolanaContext(input.sourceRpcUrl)
    const programId = publicKey(input.oftProgramId)
    const storePda = publicKey(input.oftAddress)
    const oftStore = await oft.accounts.fetchOFTStore(umi, storePda)
    const mint = new PublicKey(oftStore.tokenMint)
    const escrow = new PublicKey(oftStore.tokenEscrow)
    const tokenProgramId = input.tokenProgram ? publicKey(input.tokenProgram) : fromWeb3JsPublicKey(TOKEN_PROGRAM_ID)
    const tokenAccount = findAssociatedTokenPda(umi, {
        mint: fromWeb3JsPublicKey(mint),
        owner: signer.publicKey,
        tokenProgramId,
    })
    const mintInfo = await fetchMint(umi, fromWeb3JsPublicKey(mint))
    const amount = parseDecimalToUnits(input.amount!, mintInfo.decimals)
    const minAmount = parseDecimalToUnits(input.minAmount ?? input.amount!, mintInfo.decimals)
    const tokenBalance = (await fetchToken(umi, tokenAccount)).amount
    if (amount === 0n || amount > tokenBalance) {
        throw new Error('insufficient on-chain ytUSDT balance')
    }
    const destination = Uint8Array.from(
        Buffer.from(addressToBytes32(destinationBytes32(input.destinationEid!, input.destinationAddress!)))
    )
    const quote = await oft.quote(
        umi.rpc,
        {
            payer: signer.publicKey,
            tokenMint: fromWeb3JsPublicKey(mint),
            tokenEscrow: fromWeb3JsPublicKey(escrow),
        },
        {
            payInLzToken: false,
            dstEid: input.destinationEid!,
            to: destination,
            amountLd: amount,
            minAmountLd: minAmount,
        },
        { oft: programId },
        [],
        [SOLANA_DEVNET_LOOKUP_TABLE]
    )
    const instruction = await oft.send(
        umi.rpc,
        {
            payer: signer,
            tokenMint: fromWeb3JsPublicKey(mint),
            tokenEscrow: fromWeb3JsPublicKey(escrow),
            tokenSource: tokenAccount[0],
        },
        {
            payInLzToken: false,
            dstEid: input.destinationEid!,
            to: destination,
            amountLd: amount,
            minAmountLd: minAmount,
            nativeFee: quote.nativeFee,
        },
        { oft: programId, token: tokenProgramId }
    )
    const lookupTable = await fetchAddressLookupTable(umi, SOLANA_DEVNET_LOOKUP_TABLE)
    const builder = transactionBuilder()
        .add(setComputeUnitPrice(umi, { microLamports: 10_000n }))
        .add(setComputeUnitLimit(umi, { units: 250_000 }))
        .setAddressLookupTables([lookupTable])
        .add(instruction)
    const { signature } = await builder.sendAndConfirm(umi, {
        confirm: { commitment: 'confirmed' },
    })
    const txHash = bs58.encode(signature)
    return {
        txHash,
        scanLink: `https://testnet.layerzeroscan.com/tx/${txHash}`,
        nativeFee: quote.nativeFee.toString(),
    }
}

async function execute(input: BridgeInput) {
    if (input.action === 'quote') {
        const result = input.sourceChain === 'SOLANA'
            ? await quoteSolana(input)
            : await evmQuote(input, true)
        return {
            action: input.action,
            decimals: result.decimals,
            amountLD: result.amountLD,
            minAmountLD: result.minAmountLD,
            nativeFee: result.nativeFee,
            lzTokenFee: result.lzTokenFee,
            tokenBalance: result.tokenBalance,
            nativeBalance: result.nativeBalance,
            account: result.account,
        }
    }

    if (input.action === 'balance') {
        if (input.sourceChain === 'SOLANA') {
            throw new Error('use quote for Solana balance discovery')
        }
        const { provider, contract, signer } = evmContract(input, true)
        const decimals: number = await contract.decimals()
        return {
            action: input.action,
            account: signer!.address,
            decimals,
            tokenBalance: (await contract.balanceOf(signer!.address)).toString(),
            nativeBalance: (await provider.getBalance(signer!.address)).toString(),
        }
    }

    if (input.action === 'faucet') {
        if (input.sourceEid !== EndpointId.SEPOLIA_V2_TESTNET) {
            throw new Error('faucet is available only on Ethereum Sepolia')
        }
        const { contract } = evmContract(input, true)
        const transaction = await contract.claimTestTokens()
        const receipt = await transaction.wait()
        return { action: input.action, txHash: receipt.transactionHash }
    }

    requireSendFields(input)
    if (input.sourceChain === 'SOLANA') {
        const result = await sendSolanaBridge(input)
        return { action: input.action, ...result }
    }

    const quote = await evmQuote(input, true)
    if (BigNumber.from(quote.tokenBalance).lt(quote.amountLD)) {
        throw new Error('insufficient on-chain ytUSDT balance')
    }
    if (BigNumber.from(quote.nativeBalance).lt(quote.nativeFee)) {
        throw new Error('insufficient source-chain native gas balance')
    }

    if (input.sourceChain === 'TRON') {
        const privateKey = cleanPrivateKey().replace(/^0x/, '')
        const TronWeb = resolveTronWeb()
        const tronWeb = new TronWeb({
            fullHost: tronFullHost(input.sourceRpcUrl),
            privateKey,
        })
        const callValue = BigNumber.from(quote.nativeFee)
        if (callValue.gt(MAX_SAFE_INTEGER_BIG_NUMBER)) {
            throw new Error('Tron native bridge fee exceeds the safe integer range')
        }
        const calldata = quote.contract.interface.encodeFunctionData('send', [
            quote.sendParam,
            [quote.fee.nativeFee, quote.fee.lzTokenFee],
            quote.signer!.address,
        ])
        const trigger = await tronWeb.transactionBuilder.triggerSmartContract(
            evmToTronAddress(tronWeb, input.oftAddress),
            '',
            {
                feeLimit: DEFAULT_TRON_FEE_LIMIT_SUN,
                callValue: callValue.toNumber(),
                input: calldata.replace(/^0x/, ''),
            },
            [],
            tronWeb.defaultAddress.base58
        )
        if (!trigger.result?.result || !trigger.transaction) {
            throw new Error(decodeNodeMessage(trigger.result?.message) || 'Tron node rejected the bridge transaction')
        }
        const signed = await tronWeb.trx.sign(trigger.transaction, privateKey)
        const broadcast = await tronWeb.trx.sendRawTransaction(signed)
        if (!broadcast.result) {
            throw new Error(
                decodeNodeMessage(broadcast.message) || broadcast.code || 'failed to broadcast Tron bridge transaction'
            )
        }
        const transactionId = broadcast.txid || broadcast.transaction?.txID
        if (!transactionId) {
            throw new Error('Tron broadcast returned no transaction id')
        }
        const receipt = await waitForTronReceipt(tronWeb, transactionId)
        const receiptResult = receipt.receipt?.result || receipt.result
        if (receiptResult !== 'SUCCESS') {
            throw new Error(decodeNodeMessage(receipt.resMessage) || `Tron bridge transaction failed: ${receiptResult}`)
        }
        let guid: string | undefined
        for (const log of receipt.log || []) {
            try {
                const parsed = quote.contract.interface.parseLog({
                    data: `0x${log.data || ''}`,
                    topics: (log.topics || []).map((topic) => `0x${topic}`),
                })
                if (parsed.name === 'OFTSent') {
                    guid = parsed.args.guid
                    break
                }
            } catch {
                // Ignore endpoint and unrelated TVM logs.
            }
        }
        return {
            action: input.action,
            txHash: transactionId,
            guid,
            scanLink: `https://testnet.layerzeroscan.com/tx/${transactionId}`,
            nativeFee: quote.nativeFee,
        }
    }

    const transaction = await quote.contract.send(
        quote.sendParam,
        [quote.fee.nativeFee, quote.fee.lzTokenFee],
        quote.signer!.address,
        { value: quote.fee.nativeFee }
    )
    const receipt = await transaction.wait()
    let guid: string | undefined
    for (const log of receipt.logs) {
        try {
            const parsed = quote.contract.interface.parseLog(log)
            if (parsed.name === 'OFTSent') {
                guid = parsed.args.guid
                break
            }
        } catch {
            // Ignore endpoint and unrelated logs.
        }
    }
    return {
        action: input.action,
        txHash: receipt.transactionHash,
        guid,
        scanLink: `https://testnet.layerzeroscan.com/tx/${receipt.transactionHash}`,
        nativeFee: quote.nativeFee,
    }
}

async function main() {
    const raw = await new Promise<string>((resolve, reject) => {
        let value = ''
        process.stdin.setEncoding('utf8')
        process.stdin.on('data', (chunk) => {
            value += chunk
        })
        process.stdin.on('end', () => resolve(value))
        process.stdin.on('error', reject)
    })
    const input = JSON.parse(raw) as BridgeInput
    const result = await execute(input)
    process.stdout.write(`${RESULT_PREFIX}${JSON.stringify(result)}\n`)
}

main().catch((error) => {
    const message = error instanceof Error ? error.message : String(error)
    process.stderr.write(`YOUTIAO_BRIDGE_ERROR=${message}\n`)
    process.exitCode = 1
})
