package params

// UseGurabaNetworkConfig uses the Guraba beacon chain specific network config.
func UseGurabaNetworkConfig() {
	cfg := BeaconNetworkConfig().Copy()
	cfg.ContractDeploymentBlock = 0
	cfg.BootstrapNodes = []string{
		// Guraba network bootnodes
		// Node işə salındıqdan sonra əlavə olunacaq
	}
	OverrideBeaconNetworkConfig(cfg)
}

// GurabaConfig defines the config for the Guraba beacon chain network.
func GurabaConfig() *BeaconChainConfig {
	cfg := MainnetConfig()

	// Genesis parametrləri
	cfg.MinGenesisTime = 1770770747 // 2026-02-10 (go-ethereum genesis ilə eyni)
	cfg.GenesisDelay = 120          // Genesis-dən 2 dəqiqə sonra başla
	cfg.ConfigName = GurabaName

	// Fork versiyaları (Guraba-ya xas: 0x55 = chain ID 5502-nin prefix-i)
	cfg.GenesisForkVersion = []byte{0x55, 0x02, 0x00, 0x00}
	cfg.AltairForkEpoch = 0
	cfg.AltairForkVersion = []byte{0x55, 0x02, 0x00, 0x01}
	cfg.BellatrixForkEpoch = 0
	cfg.BellatrixForkVersion = []byte{0x55, 0x02, 0x00, 0x02}
	cfg.CapellaForkEpoch = 0
	cfg.CapellaForkVersion = []byte{0x55, 0x02, 0x00, 0x03}
	cfg.DenebForkEpoch = 0
	cfg.DenebForkVersion = []byte{0x55, 0x02, 0x00, 0x04}
	cfg.ElectraForkEpoch = 0
	cfg.ElectraForkVersion = []byte{0x55, 0x02, 0x00, 0x05}
	cfg.FuluForkEpoch = 0
	cfg.FuluForkVersion = []byte{0x55, 0x02, 0x00, 0x06}

	// Execution layer chain ID
	cfg.DepositChainID = 5502
	cfg.DepositNetworkID = 5502

	// Deposit contract (eyni ünvan go-ethereum-dakı ilə)
	cfg.DepositContractAddress = "0x4242424242424242424242424242424242424242"

	// Validator parametrləri — kiçik şəbəkə üçün uyğunlaşdırılıb
	cfg.MinGenesisActiveValidatorCount = 1   // Başlanğıcda 1 validator kifayətdir
	cfg.MinDepositAmount = 100 * 1e9              // Minimum deposit: 100 GRB (Gwei-də)
	cfg.MaxEffectiveBalance = 10000 * 1e9         // Max effective balance: 10,000 GRB
	cfg.EjectionBalance = 50 * 1e9                // Ejection: 50 GRB-dən az olsa çıxarılır
	cfg.MinActivationBalance = 100 * 1e9          // Electra: aktivləşmə üçün minimum balance (100 GRB)
	cfg.MaxEffectiveBalanceElectra = 10000 * 1e9  // Electra: max effective balance (10,000 GRB)

	// Vaxt parametrləri
	cfg.SecondsPerSlot = 12              // Hər slot 12 saniyə
	cfg.SecondsPerETH1Block = 15         // Execution layer blok vaxtı
	cfg.Eth1FollowDistance = 16          // Kiçik şəbəkə üçün (default 2048 çox böyükdür)
	cfg.TerminalTotalDifficulty = "0"    // PoS from genesis

	cfg.InitializeForkSchedule()
	return cfg
}
