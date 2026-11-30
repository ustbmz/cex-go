# Youtiao testnet OFT

This package is the on-chain transport for the Youtiao CEX testnet bridge. It
uses LayerZero V2 OFT and a six-decimal test token named `Youtiao Testnet USDT`
(`ytUSDT`). It is not Tether USDT.

## Networks

| Network | LayerZero EID | Local representation |
| --- | ---: | --- |
| Ethereum Sepolia | 40161 | `YoutiaoTestnetUSDT` OFT |
| Base Sepolia | 40245 | `YoutiaoTestnetUSDT` OFT |
| Solana Devnet | 40168 | LayerZero OFT program, mint, and OFT Store |
| Tron Shasta | 40420 | `YoutiaoTestnetUSDT` OFT compiled for Paris TVM compatibility |

Ethereum Sepolia is the only root faucet and allows one claim of 1,000
`ytUSDT` per address. The other deployments receive supply only through OFT
burn-and-mint messages.

## Security configuration

- Sepolia, Base Sepolia, and Solana Devnet pathways require both the
  LayerZero Labs and P2P DVNs.
- LayerZero's current official Tron Testnet deployment is on Shasta and its
  metadata exposes only the
  LayerZero Labs DVN. Tron testnet routes therefore use a single DVN and must
  not be represented as a multi-verifier route.
- Every route pins its peers, confirmations, executor options, and DVN
  configuration instead of inheriting mutable defaults.
- The application wallet is still custodial: the Spring service decrypts the
  user's testnet-only hot-wallet key and passes it only to the short-lived
  signer process. The key is never placed in an argument, response, or log.

## Build and test

```bash
pnpm install
pnpm compile:hardhat
pnpm test:hardhat
pnpm test:forge
avm use 0.31.1
OFT_ID=<PROGRAM_ID> anchor build
```

The Docker-based `anchor build -v` path is preferred because it produces a
verifiable Solana build. A non-verifiable local build is acceptable only for
this testnet environment and must be disclosed.

Deployment secrets belong only in the repository's ignored
`.env.ops.local`. See `.env.ops.local.example`; never copy them into this
package's tracked files.

## Testnet deployment sequence

The Solana program ID prepared for this testnet deployment is
`QUWjkncLAzLsgxuTNuC2Z41tqZwGsnEkd3BUUfbhaq3`. The program keypair and the
custodial deployer keypair are ignored files and must never be committed.

1. Deploy the verified Solana binary:

   ```bash
   solana program deploy \
     --program-id target/deploy/oft-keypair.json \
     target/verifiable/oft.so \
     --url devnet \
     --keypair .layerzero/keys/solana-deployer.json \
     --with-compute-unit-price 1000
   ```

2. Create the six-decimal Solana OFT with no independent mint authority or
   initial supply:

   ```bash
   SOLANA_KEYPAIR_PATH=.layerzero/keys/solana-deployer.json \
   RPC_URL_SOLANA_TESTNET=https://api.devnet.solana.com \
   pnpm hardhat lz:oft:solana:create \
     --eid 40168 \
     --program-id QUWjkncLAzLsgxuTNuC2Z41tqZwGsnEkd3BUUfbhaq3 \
     --only-oft-store true \
     --amount 0 \
     --local-decimals 6 \
     --shared-decimals 6 \
     --name "Youtiao Testnet USDT" \
     --symbol ytUSDT
   ```

3. Deploy the EVM/TVM OFTs with the repository-level deployment script, then
   initialize Solana config accounts and wire every peer:

   ```bash
   node ../../scripts/deploy-layerzero-oft.mjs
   pnpm hardhat lz:oft:solana:init-config --oapp-config layerzero.config.ts
   pnpm hardhat lz:oapp:wire --oapp-config layerzero.config.ts
   pnpm hardhat lz:oapp:peers:get --oapp-config layerzero.config.ts
   ```

Do not mark a deployment or route `ACTIVE` in the database until its bytecode
or program, peer, DVN, executor configuration, and a two-way quote have all
been verified. Apply `V17__layerzero_v2_oft_bridge.sql` only after the full
four-chain mesh is ready because it suspends the legacy teaching routes.
