// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @title ClaimableUSDT
/// @notice 教学项目测试 USDT：用户可以在测试网上自助 claim，方便演示充值、扫链和入账。
/// @dev 这不是生产稳定币合约。生产环境需要审计、权限治理、铸币上限和更完整的风控。
contract ClaimableUSDT {
    string public constant name = "Youtiao Claimable USDT";
    string public constant symbol = "USDT";
    uint8 public constant decimals = 6;

    address public owner;
    uint256 public totalSupply;
    uint256 public claimAmount = 1_000 * 10 ** decimals;
    uint256 public claimCooldown = 24 hours;

    mapping(address => uint256) public balanceOf;
    mapping(address => mapping(address => uint256)) public allowance;
    mapping(address => uint256) public lastClaimedAt;

    event Transfer(address indexed from, address indexed to, uint256 value);
    event Approval(address indexed holder, address indexed spender, uint256 value);
    event Claimed(address indexed account, uint256 amount, uint256 nextClaimAt);
    event ClaimRuleUpdated(uint256 claimAmount, uint256 claimCooldown);
    event OwnerTransferred(address indexed previousOwner, address indexed nextOwner);

    modifier onlyOwner() {
        require(msg.sender == owner, "ONLY_OWNER");
        _;
    }

    constructor() {
        owner = msg.sender;
        emit OwnerTransferred(address(0), msg.sender);
    }

    /// @notice 用户给自己 claim 测试 USDT，用于前端教学和链上充值测试。
    function claim() external {
        _claimTo(msg.sender);
    }

    /// @notice 给指定地址 claim，方便课堂里直接给某个充值地址打测试币。
    function claimTo(address account) external {
        _claimTo(account);
    }

    /// @notice owner 可调整每次领取数量和冷却时间，便于不同课堂演示节奏。
    function setClaimRule(uint256 nextClaimAmount, uint256 nextClaimCooldown) external onlyOwner {
        require(nextClaimAmount > 0, "CLAIM_AMOUNT_ZERO");
        claimAmount = nextClaimAmount;
        claimCooldown = nextClaimCooldown;
        emit ClaimRuleUpdated(nextClaimAmount, nextClaimCooldown);
    }

    /// @notice owner 后门 mint 仅用于教学初始化，不建议在真实资产合约里保留。
    function ownerMint(address account, uint256 amount) external onlyOwner {
        _mint(account, amount);
    }

    function transferOwnership(address nextOwner) external onlyOwner {
        require(nextOwner != address(0), "OWNER_ZERO");
        emit OwnerTransferred(owner, nextOwner);
        owner = nextOwner;
    }

    function transfer(address to, uint256 amount) external returns (bool) {
        _transfer(msg.sender, to, amount);
        return true;
    }

    function approve(address spender, uint256 amount) external returns (bool) {
        allowance[msg.sender][spender] = amount;
        emit Approval(msg.sender, spender, amount);
        return true;
    }

    function transferFrom(address from, address to, uint256 amount) external returns (bool) {
        uint256 currentAllowance = allowance[from][msg.sender];
        require(currentAllowance >= amount, "ALLOWANCE_LOW");
        if (currentAllowance != type(uint256).max) {
            allowance[from][msg.sender] = currentAllowance - amount;
            emit Approval(from, msg.sender, allowance[from][msg.sender]);
        }
        _transfer(from, to, amount);
        return true;
    }

    function _claimTo(address account) private {
        require(account != address(0), "ACCOUNT_ZERO");
        uint256 nextClaimAt = lastClaimedAt[account] + claimCooldown;
        require(block.timestamp >= nextClaimAt, "CLAIM_COOLDOWN");
        lastClaimedAt[account] = block.timestamp;
        _mint(account, claimAmount);
        emit Claimed(account, claimAmount, block.timestamp + claimCooldown);
    }

    function _mint(address account, uint256 amount) private {
        require(account != address(0), "MINT_TO_ZERO");
        totalSupply += amount;
        balanceOf[account] += amount;
        emit Transfer(address(0), account, amount);
    }

    function _transfer(address from, address to, uint256 amount) private {
        require(to != address(0), "TRANSFER_TO_ZERO");
        uint256 fromBalance = balanceOf[from];
        require(fromBalance >= amount, "BALANCE_LOW");
        balanceOf[from] = fromBalance - amount;
        balanceOf[to] += amount;
        emit Transfer(from, to, amount);
    }
}
