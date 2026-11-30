import assert from 'node:assert'

import { ethers } from 'hardhat'
import hre from 'hardhat'

const contractName = 'YoutiaoTestnetUSDT'

async function main() {
    const transactionHash = process.env.RECOVERY_TX_HASH?.trim()
    assert(transactionHash, 'RECOVERY_TX_HASH is required')

    const receipt = await ethers.provider.getTransactionReceipt(transactionHash)
    assert(receipt, `transaction receipt not found: ${transactionHash}`)
    assert(receipt.status === 1, `deployment transaction failed: ${transactionHash}`)
    assert(receipt.contractAddress, `transaction did not create a contract: ${transactionHash}`)

    const artifact = await hre.deployments.getExtendedArtifact(contractName)
    const endpoint = await hre.deployments.get('EndpointV2')
    const { deployer } = await hre.getNamedAccounts()
    const faucetEnabled = hre.network.name === 'sepolia'
    const contract = new ethers.Contract(receipt.contractAddress, artifact.abi, ethers.provider)

    assert.equal((await contract.owner()).toLowerCase(), deployer.toLowerCase(), 'owner mismatch')
    assert.equal(Number(await contract.decimals()), 6, 'decimals mismatch')
    assert.equal(await contract.faucetEnabled(), faucetEnabled, 'faucet configuration mismatch')
    assert.equal((await contract.endpoint()).toLowerCase(), endpoint.address.toLowerCase(), 'endpoint mismatch')

    await hre.deployments.save(contractName, {
        address: receipt.contractAddress,
        abi: artifact.abi,
        transactionHash,
        receipt: receipt as any,
        args: [endpoint.address, deployer, faucetEnabled],
        bytecode: artifact.bytecode,
        deployedBytecode: artifact.deployedBytecode,
        metadata: artifact.metadata,
        userdoc: artifact.userdoc,
        devdoc: artifact.devdoc,
        methodIdentifiers: artifact.methodIdentifiers,
        storageLayout: artifact.storageLayout,
    })

    process.stdout.write(
        `${hre.network.name}: recovered ${contractName} at ${receipt.contractAddress} from ${transactionHash}\n`
    )
}

main().catch((error) => {
    console.error(error)
    process.exitCode = 1
})
