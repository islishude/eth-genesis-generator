## Genesis contract

`init --execution-contracts system` includes the System group,
`init --execution-contracts utils` includes the Utils group, and
`init --execution-contracts all` includes both groups. The System group is the default for every genesis fork.

Each predeploy starts with nonce 1 and zero balance before prefunding.
The generator uses the pinned Geth `core.SystemContractAllocs()` for protocol
contract addresses, runtime code and initial storage. The deterministic
deployment factory belongs to `utils` and uses Geth's `params` directly.
The configurable validator deposit contract uses the devnet runtime and initial
deposit-tree storage. Its runtime and the five remaining utility runtimes are
defined in [contract_data.go](./contract_data.go).

### System

- 0x4242424242424242424242424242424242424242 [DepositContract](https://github.com/protolambda/merge-genesis-tools)
- 0x000F3df6D732807Ef1319fB7B8bB8522d0Beac02 [EIP-4788](https://eips.ethereum.org/EIPS/eip-4788) Beacon Roots contract
- 0x0000F90827F1C53a10cb7A02335B175320002935 [EIP-2935](https://eips.ethereum.org/EIPS/eip-2935) Serve historical block hashes from state
- 0x0000BBdDc7CE488642fb579F8B00f3a590007251 [EIP-7251](https://eips.ethereum.org/EIPS/eip-7251) Increase the MAX_EFFECTIVE_BALANCE
- 0x00000961Ef480Eb55e80D19ad83579A64c007002 [EIP-7002](https://eips.ethereum.org/EIPS/eip-7002) Execution layer triggerable withdrawals

The `system` and `all` profiles also predeploy the following
[EIP-8282 contracts](https://eips.ethereum.org/EIPS/eip-8282).

- `0x0000BFF46984E3725691FA540A8C7589300D8282` — Builder deposit contract
- `0x000064D678505AD48F8CCB093BC65613800E8282` — Builder exit contract

Both profiles include the EIP-8483 registration contracts. Geth initializes
storage slot 0 to `2^256 - 2` so the fixed fee applies until the first system
call. Predeployment leaves the Bogota fork unscheduled.

- `0x0000A087e18201ADFAb5f03b33Cb571F7E158344` — Validator PQ registration
- `0x00001d225e8c1148b8f9C412a514727f9808ee20` — Builder PQ registration

### Utils

- 0x4e59b44847b379578588920ca78fbf26c0b4956c [EIP-7997](https://eips.ethereum.org/EIPS/eip-7997) Deterministic Factory Contract
- 0x1820a4B7618BdE71Dce8cdc73aAB6C95905faD24 [EIP-1820](https://eips.ethereum.org/EIPS/eip-1820) Pseudo-introspection Registry Contract
- 0x13b0D85CcB8bf860b6b79AF3029fCA081AE9beF2 [Create2Deployer](https://optimistic.etherscan.io/address/0x13b0D85CcB8bf860b6b79AF3029fCA081AE9beF2#code)
- 0xba5Ed099633D3B313e4D5F7bdc1305d3c28ba5Ed [CreateX](https://github.com/pcaversaccio/createx)
- 0xcA11bde05977b3631167028862bE2a173976CA11 [Multicall3](https://www.multicall3.com/)
- 0x000000000022D473030F116dDEE9F6B43aC78BA3 [Permit2](https://github.com/Uniswap/permit2)
