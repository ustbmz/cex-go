// SPDX-License-Identifier: MIT
pragma solidity ^0.8.22;

import { Ownable } from "@openzeppelin/contracts/access/Ownable.sol";
import { OFT } from "@layerzerolabs/oft-evm/contracts/OFT.sol";

/// @notice Testnet-only USDT-shaped OFT for the Youtiao CEX LayerZero bridge.
/// @dev Exactly one deployment (Ethereum Sepolia) enables the one-time faucet.
///      Every other chain receives supply only through LayerZero burn-and-mint.
contract YoutiaoTestnetUSDT is OFT {
    uint256 public constant FAUCET_AMOUNT = 1_000 * 10 ** 6;

    bool public immutable faucetEnabled;
    mapping(address account => bool claimed) public faucetClaimed;

    error FaucetDisabled();
    error FaucetAlreadyClaimed();

    constructor(
        address _lzEndpoint,
        address _delegate,
        bool _faucetEnabled
    ) OFT("Youtiao Testnet USDT", "ytUSDT", _lzEndpoint, _delegate) Ownable(_delegate) {
        faucetEnabled = _faucetEnabled;
    }

    function decimals() public pure override returns (uint8) {
        return 6;
    }

    function claimTestTokens() external {
        if (!faucetEnabled) revert FaucetDisabled();
        if (faucetClaimed[msg.sender]) revert FaucetAlreadyClaimed();

        faucetClaimed[msg.sender] = true;
        _mint(msg.sender, FAUCET_AMOUNT);
    }
}
