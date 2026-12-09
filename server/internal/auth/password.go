package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Parameters of Argon2id for new hashes (ADR 0020): the first configuration
// that OWASP recommends, 19 MiB of memory, 2 passes, one lane. Each hash
// stores its own parameters, so raising them later leaves the existing
// hashes readable.
const (
	argonMemoryKiB = 19 * 1024
	argonPasses    = 2
	argonLanes     = 1
	argonKeyLength = 32
	argonSaltBytes = 16
)

// phcPrefix starts every hash: the PHC string format of Argon2id, version
// 1.3 (19). The migration of user_account checks it too.
const phcPrefix = "$argon2id$v=19$"

// paramsFormat writes and reads the parameters of a hash.
const paramsFormat = "m=%d,t=%d,p=%d"

// errMalformedHash: a stored hash cannot be read. It never comes from what a
// client sends, only from the database.
var errMalformedHash = errors.New("malformed password hash")

// argonParams are the parameters of one hash.
type argonParams struct {
	memoryKiB uint32
	passes    uint32
	lanes     uint8
}

var currentParams = argonParams{memoryKiB: argonMemoryKiB, passes: argonPasses, lanes: argonLanes}

// HashPassword returns the Argon2id hash of password with a new random salt,
// in the PHC string format:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>
//
// salt and hash in unpadded standard base64. The whole password is hashed,
// whatever its length: Argon2id truncates nothing, unlike bcrypt.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("draw a salt: %w", err)
	}
	key := deriveKey(password, salt, currentParams)
	return phcPrefix +
		fmt.Sprintf(paramsFormat, currentParams.memoryKiB, currentParams.passes, currentParams.lanes) +
		"$" + base64.RawStdEncoding.EncodeToString(salt) +
		"$" + base64.RawStdEncoding.EncodeToString(key), nil
}

// VerifyPassword reports whether password matches encoded, a hash from
// HashPassword, with the parameters stored in encoded. The comparison takes
// the same time wherever the first difference lies.
func VerifyPassword(encoded, password string) (bool, error) {
	params, salt, want, err := parseHash(encoded)
	if err != nil {
		return false, err
	}
	got := deriveKey(password, salt, params)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func deriveKey(password string, salt []byte, params argonParams) []byte {
	return argon2.IDKey([]byte(password), salt, params.passes, params.memoryKiB, params.lanes, argonKeyLength)
}

// parseHash reads a hash written by HashPassword. Parameters that argon2
// would reject, or panic on, are refused here, as is a key of another
// length than argonKeyLength.
func parseHash(encoded string) (argonParams, []byte, []byte, error) {
	rest, ok := strings.CutPrefix(encoded, phcPrefix)
	if !ok {
		return argonParams{}, nil, nil, errMalformedHash
	}
	fields := strings.Split(rest, "$")
	if len(fields) != 3 {
		return argonParams{}, nil, nil, errMalformedHash
	}
	var params argonParams
	_, err := fmt.Sscanf(fields[0], paramsFormat, &params.memoryKiB, &params.passes, &params.lanes)
	// Sscanf ignores what follows the last number: writing the parameters
	// back must give the same text.
	if err != nil || fmt.Sprintf(paramsFormat, params.memoryKiB, params.passes, params.lanes) != fields[0] ||
		params.passes < 1 || params.lanes < 1 || params.memoryKiB < 8*uint32(params.lanes) {
		return argonParams{}, nil, nil, errMalformedHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(fields[1])
	key, keyErr := base64.RawStdEncoding.DecodeString(fields[2])
	// The key length is not a parameter: every hash has argonKeyLength bytes.
	if saltErr != nil || keyErr != nil || len(salt) == 0 || len(key) != argonKeyLength {
		return argonParams{}, nil, nil, errMalformedHash
	}
	return params, salt, key, nil
}
