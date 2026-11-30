// SPDX-License-Identifier: MIT
pragma solidity ^0.8.22;

import { YoutiaoTestnetUSDT } from "../MyOFT.sol";

// @dev WARNING: This is for testing purposes only
contract MyOFTMock is YoutiaoTestnetUSDT {
    constructor(
        address _lzEndpoint,
        address _delegate
    ) YoutiaoTestnetUSDT(_lzEndpoint, _delegate, false) {}

    function mint(address _to, uint256 _amount) public {
        _mint(_to, _amount);
    }
}
