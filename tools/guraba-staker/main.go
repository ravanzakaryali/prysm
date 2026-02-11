// guraba-staker: Guraba blockchain-də validator olmaq üçün staking aləti.
// BLS key yaradır, deposit data hazırlayır, deposit contract-a transaction göndərir.
//
// İstifadə:
//
//	go run ./tools/guraba-staker \
//	  --rpc-url http://localhost:8545 \
//	  --private-key 0x... \
//	  --withdrawal-address 0xa6a4F8668B7AC4Cf896a458Ef8aA52a466c4b738 \
//	  --amount 100 \
//	  --output-dir ./validator_keys
package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OffchainLabs/prysm/v7/beacon-chain/core/signing"
	"github.com/OffchainLabs/prysm/v7/config/params"
	"github.com/OffchainLabs/prysm/v7/crypto/bls"
	ethpb "github.com/OffchainLabs/prysm/v7/proto/prysm/v1alpha1"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"
	keystorev4 "github.com/wealdtech/go-eth2-wallet-encryptor-keystorev4"
)

const (
	gurabaChainID       = 5502
	depositContractAddr = "0x4242424242424242424242424242424242424242"
	depositContractABI  = `[{"inputs":[{"internalType":"bytes","name":"pubkey","type":"bytes"},{"internalType":"bytes","name":"withdrawal_credentials","type":"bytes"},{"internalType":"bytes","name":"signature","type":"bytes"},{"internalType":"bytes32","name":"deposit_data_root","type":"bytes32"}],"name":"deposit","outputs":[],"stateMutability":"payable","type":"function"}]`
)

var (
	rpcURL            = flag.String("rpc-url", "http://localhost:8545", "Geth JSON-RPC URL")
	privateKey        = flag.String("private-key", "", "ETH1 private key (hex) — deposit ödəmək üçün")
	withdrawalAddress = flag.String("withdrawal-address", "", "ETH1 withdrawal address (0x01 credentials)")
	amount            = flag.Uint64("amount", 100, "Deposit amount in GRB (minimum 100)")
	outputDir         = flag.String("output-dir", "./validator_keys", "Validator keystore-un saxlanacağı qovluq")
	keystorePassword  = flag.String("keystore-password", "guraba123", "Keystore şifrəsi")
)

func main() {
	flag.Parse()

	// Validate flags
	if *privateKey == "" {
		log.Fatal("--private-key tələb olunur (GRB hesabının private key-i)")
	}
	if *withdrawalAddress == "" {
		log.Fatal("--withdrawal-address tələb olunur (withdrawal üçün ETH1 ünvanı)")
	}
	if *amount < 1 {
		log.Fatal("--amount minimum 1 GRB olmalıdır")
	}

	// Activate Guraba config for correct domain computation
	if err := params.SetActive(params.GurabaConfig()); err != nil {
		log.Fatalf("Guraba config aktivləşmə xətası: %v", err)
	}

	fmt.Println("=== Guraba Staker ===")
	fmt.Printf("Deposit amount: %d GRB\n", *amount)
	fmt.Printf("Withdrawal address: %s\n", *withdrawalAddress)
	fmt.Println()

	// Step 1: Generate BLS validator key
	fmt.Println("[1/4] BLS validator key yaradılır...")
	validatorKey, err := bls.RandKey()
	if err != nil {
		log.Fatalf("BLS key yaratma xətası: %v", err)
	}
	pubkeyHex := hex.EncodeToString(validatorKey.PublicKey().Marshal())
	fmt.Printf("  Validator pubkey: 0x%s\n", pubkeyHex)

	// Step 2: Create deposit data
	fmt.Println("[2/4] Deposit data yaradılır...")
	amountGwei := *amount * 1e9 // GRB -> Gwei
	depositData, depositDataRoot, err := createDepositData(validatorKey, common.HexToAddress(*withdrawalAddress), amountGwei)
	if err != nil {
		log.Fatalf("Deposit data yaratma xətası: %v", err)
	}
	fmt.Printf("  Deposit data root: 0x%s\n", hex.EncodeToString(depositDataRoot[:]))

	// Step 3: Send deposit transaction
	fmt.Println("[3/4] Deposit transaction göndərilir...")
	txHash, err := sendDeposit(depositData, depositDataRoot, amountGwei)
	if err != nil {
		log.Fatalf("Deposit transaction xətası: %v", err)
	}
	fmt.Printf("  TX hash: %s\n", txHash.Hex())

	// Step 4: Save keystore
	fmt.Println("[4/4] Validator keystore saxlanılır...")
	keystorePath, err := saveKeystore(validatorKey, *keystorePassword, *outputDir)
	if err != nil {
		log.Fatalf("Keystore saxlama xətası: %v", err)
	}
	fmt.Printf("  Keystore: %s\n", keystorePath)

	// Summary
	fmt.Println()
	fmt.Println("=== Uğurlu! ===")
	fmt.Printf("Validator pubkey: 0x%s\n", pubkeyHex)
	fmt.Printf("TX hash: %s\n", txHash.Hex())
	fmt.Printf("Keystore: %s\n", keystorePath)
	fmt.Println()
	fmt.Println("Növbəti addımlar:")
	fmt.Println("  1. Transaction-un block-a daxil olmasını gözləyin (12 saniyə)")
	fmt.Println("  2. Validator client başladın:")
	fmt.Printf("     validator --datadir %s --wallet-password-file <password_file> --guraba\n", *outputDir)
	fmt.Println("  3. Validator ~4 epoch (~26 dəqiqə) sonra aktivləşəcək")
}

// createDepositData builds deposit data with ETH1 address withdrawal credentials (0x01 prefix).
func createDepositData(validatorKey bls.SecretKey, withdrawalAddr common.Address, amountGwei uint64) (*ethpb.Deposit_Data, [32]byte, error) {
	pubkey := validatorKey.PublicKey().Marshal()

	// Build 0x01 withdrawal credentials: 0x01 + 11 zero bytes + 20 byte address
	withdrawalCreds := make([]byte, 32)
	withdrawalCreds[0] = 0x01 // ETH1_ADDRESS_WITHDRAWAL_PREFIX
	copy(withdrawalCreds[12:], withdrawalAddr.Bytes())

	// Build deposit message
	depositMessage := &ethpb.DepositMessage{
		PublicKey:             pubkey,
		WithdrawalCredentials: withdrawalCreds,
		Amount:                amountGwei,
	}

	// Hash tree root of deposit message
	sr, err := depositMessage.HashTreeRoot()
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("message hash tree root: %w", err)
	}

	// Compute signing domain for DOMAIN_DEPOSIT
	// For deposits: forkVersion = GenesisForkVersion, genesisValidatorsRoot = zero
	domain, err := signing.ComputeDomain(
		params.BeaconConfig().DomainDeposit,
		params.BeaconConfig().GenesisForkVersion,
		nil, // genesisValidatorsRoot = zero for deposits
	)
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("compute domain: %w", err)
	}

	// Compute signing root
	root, err := (&ethpb.SigningData{ObjectRoot: sr[:], Domain: domain}).HashTreeRoot()
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("signing root: %w", err)
	}

	// Sign with validator BLS key
	di := &ethpb.Deposit_Data{
		PublicKey:             pubkey,
		WithdrawalCredentials: withdrawalCreds,
		Amount:                amountGwei,
		Signature:             validatorKey.Sign(root[:]).Marshal(),
	}

	// Compute deposit data root
	dr, err := di.HashTreeRoot()
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("deposit data root: %w", err)
	}

	return di, dr, nil
}

// sendDeposit sends the deposit transaction to the deposit contract.
func sendDeposit(dd *ethpb.Deposit_Data, depositDataRoot [32]byte, amountGwei uint64) (common.Hash, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Connect to geth
	client, err := ethclient.Dial(*rpcURL)
	if err != nil {
		return common.Hash{}, fmt.Errorf("geth bağlantı xətası: %w", err)
	}
	defer client.Close()

	// Parse private key
	key := strings.TrimPrefix(*privateKey, "0x")
	ecdsaKey, err := crypto.HexToECDSA(key)
	if err != nil {
		return common.Hash{}, fmt.Errorf("private key parse xətası: %w", err)
	}

	pubKeyECDSA, ok := ecdsaKey.Public().(*ecdsa.PublicKey)
	if !ok {
		return common.Hash{}, fmt.Errorf("public key cast xətası")
	}
	fromAddress := crypto.PubkeyToAddress(*pubKeyECDSA)

	// Get nonce
	nonce, err := client.PendingNonceAt(ctx, fromAddress)
	if err != nil {
		return common.Hash{}, fmt.Errorf("nonce xətası: %w", err)
	}

	// Parse ABI and encode function call
	parsed, err := abi.JSON(strings.NewReader(depositContractABI))
	if err != nil {
		return common.Hash{}, fmt.Errorf("ABI parse xətası: %w", err)
	}

	input, err := parsed.Pack("deposit",
		dd.PublicKey,
		dd.WithdrawalCredentials,
		dd.Signature,
		depositDataRoot,
	)
	if err != nil {
		return common.Hash{}, fmt.Errorf("ABI encode xətası: %w", err)
	}

	// Convert amount from Gwei to Wei for msg.value
	amountWei := new(big.Int).Mul(
		new(big.Int).SetUint64(amountGwei),
		big.NewInt(1_000_000_000), // Gwei -> Wei
	)

	// Get gas price
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		return common.Hash{}, fmt.Errorf("gas price xətası: %w", err)
	}

	// Build transaction
	contractAddr := common.HexToAddress(depositContractAddr)
	tx := types.NewTransaction(
		nonce,
		contractAddr,
		amountWei,
		500_000, // gas limit
		gasPrice,
		input,
	)

	// Sign transaction
	chainID := big.NewInt(gurabaChainID)
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), ecdsaKey)
	if err != nil {
		return common.Hash{}, fmt.Errorf("transaction sign xətası: %w", err)
	}

	// Send
	if err := client.SendTransaction(ctx, signedTx); err != nil {
		return common.Hash{}, fmt.Errorf("transaction göndərmə xətası: %w", err)
	}

	return signedTx.Hash(), nil
}

// saveKeystore saves the BLS validator key as an EIP-2335 keystore JSON file.
func saveKeystore(key bls.SecretKey, password, outputDir string) (string, error) {
	if err := os.MkdirAll(outputDir, 0700); err != nil {
		return "", fmt.Errorf("qovluq yaratma xətası: %w", err)
	}

	encryptor := keystorev4.New()
	cryptoFields, err := encryptor.Encrypt(key.Marshal(), password)
	if err != nil {
		return "", fmt.Errorf("encrypt xətası: %w", err)
	}

	pubkeyHex := hex.EncodeToString(key.PublicKey().Marshal())
	keystore := map[string]interface{}{
		"crypto":  cryptoFields,
		"uuid":    uuid.New().String(),
		"pubkey":  pubkeyHex,
		"version": 4,
		"path":    "m/12381/3600/0/0/0",
	}

	data, err := json.MarshalIndent(keystore, "", "  ")
	if err != nil {
		return "", fmt.Errorf("JSON marshal xətası: %w", err)
	}

	filename := fmt.Sprintf("keystore-guraba-%s.json", pubkeyHex[:8])
	fullPath := filepath.Join(outputDir, filename)
	if err := os.WriteFile(fullPath, data, 0600); err != nil {
		return "", fmt.Errorf("fayl yazma xətası: %w", err)
	}

	// Also save the password to a file for convenience
	pwdFile := filepath.Join(outputDir, "password.txt")
	if err := os.WriteFile(pwdFile, []byte(password), 0600); err != nil {
		return "", fmt.Errorf("password fayl xətası: %w", err)
	}

	return fullPath, nil
}
