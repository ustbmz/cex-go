import { EndpointId } from '@layerzerolabs/lz-definitions'
import { ExecutorOptionType } from '@layerzerolabs/lz-v2-utilities'
import { generateConnectionsConfig } from '@layerzerolabs/metadata-tools'
import { OAppEnforcedOption, OmniPointHardhat } from '@layerzerolabs/toolbox-hardhat'

import { getOftStoreAddress } from './tasks/solana'

// Note:  Do not use address for EVM OmniPointHardhat contracts.  Contracts are loaded using hardhat-deploy.
// If you do use an address, ensure artifacts exists.
const sepoliaContract: OmniPointHardhat = {
    eid: EndpointId.SEPOLIA_V2_TESTNET,
    contractName: 'YoutiaoTestnetUSDT',
}

const baseSepoliaContract: OmniPointHardhat = {
    eid: EndpointId.BASESEP_V2_TESTNET,
    contractName: 'YoutiaoTestnetUSDT',
}

const tronContract: OmniPointHardhat = {
    eid: EndpointId.TRON_V2_TESTNET,
    contractName: 'YoutiaoTestnetUSDT',
}

const solanaContract: OmniPointHardhat = {
    eid: EndpointId.SOLANA_V2_TESTNET,
    address: getOftStoreAddress(EndpointId.SOLANA_V2_TESTNET),
}

const EVM_ENFORCED_OPTIONS: OAppEnforcedOption[] = [
    {
        msgType: 1,
        optionType: ExecutorOptionType.LZ_RECEIVE,
        gas: 80000,
        value: 0,
    },
]

const CU_LIMIT = 200000 // This represents the CU limit for executing the `lz_receive` function on Solana.
const SPL_TOKEN_ACCOUNT_RENT_VALUE = 2039280 // This figure represents lamports (https://solana.com/docs/references/terminology#lamport) on Solana. Read below for more details.
/*
 *  Elaboration on `value` when sending OFTs to Solana:
 *   When sending OFTs to Solana, SOL is needed for rent (https://solana.com/docs/core/accounts#rent) to initialize the recipient's token account.
 *   The `2039280` lamports value is the exact rent value needed for SPL token accounts (0.00203928 SOL).
 *   For Token2022 token accounts, you will need to increase `value` to a higher amount, which depends on the token account size, which in turn depends on the extensions that you enable.
 */

const SOLANA_ENFORCED_OPTIONS: OAppEnforcedOption[] = [
    {
        msgType: 1,
        optionType: ExecutorOptionType.LZ_RECEIVE,
        gas: CU_LIMIT,
        value: SPL_TOKEN_ACCOUNT_RENT_VALUE,
    },
]

// P2P and LayerZero Labs are both deployed on Sepolia, Base Sepolia, and Solana Devnet.
// Tron Testnet currently exposes only the LayerZero Labs DVN in LayerZero's official
// deployment metadata, so Tron pathways cannot honestly claim a multi-DVN quorum yet.
const MULTI_DVN_SECURITY: [string[], []] = [['LayerZero Labs', 'P2P'], []]
const TRON_TESTNET_SECURITY: [string[], []] = [['LayerZero Labs'], []]

// Learn about Message Execution Options: https://docs.layerzero.network/v2/developers/solana/oft/overview#message-execution-options
// Learn more about the Simple Config Generator - https://docs.layerzero.network/v2/developers/evm/technical-reference/simple-config
async function createLayerZeroConfig() {
    // note: pathways declared here are automatically bidirectional
    // if you declare A,B there's no need to declare B,A
    const connections = await generateConnectionsConfig([
        [
            sepoliaContract,
            solanaContract, // Chain B contract
            // DVN config: [ requiredDVN[], [ optionalDVN[], optionalDVNThreshold ] ]
            //   - requiredDVNs: every listed DVN must verify each message — set these explicitly.
            //   - optionalDVNs: an empty array pins "no optional DVNs"; it does NOT inherit the
            //     on-chain default. For an optional quorum, pass [[...DVNs], threshold].
            MULTI_DVN_SECURITY, // [ requiredDVN[], [ optionalDVN[], threshold ] ]
            [15, 32], // [A to B confirmations, B to A confirmations]
            [SOLANA_ENFORCED_OPTIONS, EVM_ENFORCED_OPTIONS], // Chain B enforcedOptions, Chain A enforcedOptions
        ],
        [
            baseSepoliaContract,
            solanaContract,
            MULTI_DVN_SECURITY,
            [15, 32],
            [SOLANA_ENFORCED_OPTIONS, EVM_ENFORCED_OPTIONS],
        ],
        [
            tronContract,
            solanaContract,
            TRON_TESTNET_SECURITY,
            [15, 32],
            [SOLANA_ENFORCED_OPTIONS, EVM_ENFORCED_OPTIONS],
        ],
        [
            sepoliaContract,
            baseSepoliaContract,
            MULTI_DVN_SECURITY,
            [15, 15],
            [EVM_ENFORCED_OPTIONS, EVM_ENFORCED_OPTIONS],
        ],
        [
            sepoliaContract,
            tronContract,
            TRON_TESTNET_SECURITY,
            [15, 15],
            [EVM_ENFORCED_OPTIONS, EVM_ENFORCED_OPTIONS],
        ],
        [
            baseSepoliaContract,
            tronContract,
            TRON_TESTNET_SECURITY,
            [15, 15],
            [EVM_ENFORCED_OPTIONS, EVM_ENFORCED_OPTIONS],
        ],
    ])

    return {
        contracts: [
            { contract: sepoliaContract },
            { contract: baseSepoliaContract },
            { contract: tronContract },
            { contract: solanaContract },
        ],
        connections,
    }
}

// This workspace runs ts-node in CommonJS mode. `export =` makes the dynamic
// config loader receive the factory function itself instead of `{ default: fn }`.
export = createLayerZeroConfig
