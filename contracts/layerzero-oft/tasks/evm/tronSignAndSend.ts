import { subtask, types } from 'hardhat/config'

const TASK_YOUTIAO_TRON_SIGN_AND_SEND = 'youtiao:tron:sign-and-send'
const TRON_V2_TESTNET_EID = 40420
const DEFAULT_SHASTA_HOST = 'https://api.shasta.trongrid.io'
const DEFAULT_FEE_LIMIT_SUN = 1_000_000_000
const RECEIPT_POLL_INTERVAL_MS = 2_000
const RECEIPT_TIMEOUT_MS = 120_000

interface OmniPoint {
    eid: number
    address: string
}

interface OmniTransaction {
    point: OmniPoint
    data: string
    description?: string
}

interface TronTransactionInfo {
    id?: string
    result?: string
    receipt?: {
        result?: string
    }
    resMessage?: string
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

const delay = (milliseconds: number): Promise<void> =>
    new Promise((resolve) => {
        setTimeout(resolve, milliseconds)
    })

const decodeNodeMessage = (message?: string): string | undefined => {
    if (!message) {
        return undefined
    }

    try {
        return Buffer.from(message, 'hex').toString('utf8')
    } catch {
        return message
    }
}

const toTronAddress = (tronWeb: TronWebLike, evmAddress: string): string => {
    const normalized = evmAddress.replace(/^0x/, '')
    if (!/^[0-9a-fA-F]{40}$/.test(normalized)) {
        throw new Error(`Invalid TVM contract address: ${evmAddress}`)
    }

    return tronWeb.address.fromHex(`41${normalized}`)
}

const resolveTronWeb = (): TronWebConstructor => {
    const imported = require('tronweb') as TronWebConstructor | { default: TronWebConstructor }
    return typeof imported === 'function' ? imported : imported.default
}

const waitForReceipt = async (tronWeb: TronWebLike, transactionId: string): Promise<TronTransactionInfo> => {
    const deadline = Date.now() + RECEIPT_TIMEOUT_MS

    while (Date.now() < deadline) {
        const receipt = await tronWeb.trx.getTransactionInfo(transactionId)
        if (receipt.id) {
            return receipt
        }
        await delay(RECEIPT_POLL_INTERVAL_MS)
    }

    throw new Error(`Timed out waiting for Shasta transaction ${transactionId}`)
}

subtask(TASK_YOUTIAO_TRON_SIGN_AND_SEND, 'Sign and send LayerZero wiring transactions through Tron TVM')
    .addParam('transactions', 'LayerZero OmniTransactions', undefined, types.any)
    .addOptionalParam('ci', 'Continuous integration mode', true, types.boolean)
    .addOptionalParam('logger', 'LayerZero logger', undefined, types.any)
    .addOptionalParam('createSigner', 'Unused standard EVM signer factory', undefined, types.any)
    .setAction(async ({ transactions, logger }: { transactions: OmniTransaction[]; logger?: Console }) => {
        const privateKey = process.env.PRIVATE_KEY
        if (!privateKey) {
            throw new Error('PRIVATE_KEY is required for Tron wiring')
        }

        const TronWeb = resolveTronWeb()
        const shastaHost = process.env.LAYERZERO_TRON_SHASTA_API_URL || DEFAULT_SHASTA_HOST
        const tronWeb = new TronWeb({ fullHost: shastaHost, privateKey })
        const successes: Array<{ transaction: OmniTransaction; receipt: TronTransactionInfo }> = []
        const errors: Array<{ transaction: OmniTransaction; error: Error }> = []

        for (const [index, transaction] of transactions.entries()) {
            if (transaction.point.eid !== TRON_V2_TESTNET_EID) {
                const error = new Error(
                    `Refusing to submit non-Tron transaction for EID ${transaction.point.eid} through TVM`
                )
                errors.push({ transaction, error })
                break
            }

            try {
                logger?.info?.(
                    `Submitting Shasta wiring transaction ${index + 1}/${transactions.length}: ${
                        transaction.description || transaction.point.address
                    }`
                )

                const contractAddress = toTronAddress(tronWeb, transaction.point.address)
                const trigger = await tronWeb.transactionBuilder.triggerSmartContract(
                    contractAddress,
                    '',
                    {
                        feeLimit: DEFAULT_FEE_LIMIT_SUN,
                        input: transaction.data.replace(/^0x/, ''),
                    },
                    [],
                    tronWeb.defaultAddress.base58
                )

                if (!trigger.result?.result || !trigger.transaction) {
                    throw new Error(decodeNodeMessage(trigger.result?.message) || 'Shasta node rejected the transaction')
                }

                const signed = await tronWeb.trx.sign(trigger.transaction, privateKey)
                const broadcast = await tronWeb.trx.sendRawTransaction(signed)
                if (!broadcast.result) {
                    throw new Error(
                        decodeNodeMessage(broadcast.message) || broadcast.code || 'Failed to broadcast Shasta transaction'
                    )
                }

                const transactionId = broadcast.txid || broadcast.transaction?.txID
                if (!transactionId) {
                    throw new Error('Shasta broadcast did not return a transaction id')
                }

                const receipt = await waitForReceipt(tronWeb, transactionId)
                const result = receipt.receipt?.result || receipt.result
                if (result !== 'SUCCESS') {
                    throw new Error(decodeNodeMessage(receipt.resMessage) || `Shasta transaction failed: ${result}`)
                }

                successes.push({ transaction, receipt })
                logger?.info?.(`Confirmed Shasta transaction ${transactionId}`)
            } catch (cause) {
                const error = cause instanceof Error ? cause : new Error(String(cause))
                errors.push({ transaction, error })
                logger?.error?.(`Shasta wiring stopped: ${error.message}`)
                break
            }
        }

        const pending = transactions.slice(successes.length + errors.length)
        return [successes, errors, pending]
    })

export { TASK_YOUTIAO_TRON_SIGN_AND_SEND }
