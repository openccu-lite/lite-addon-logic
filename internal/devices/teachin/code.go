package teachin

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
)

// The HmIP pairing data on a device's sticker (homematic-manager's hmipKey, its B-72): the QR
// code holds `<4 chars>SG<SGTIN, 24 hex>DLK<key, 32 hex>`; the print shows the SGTIN in groups of
// four and the key as 26 characters of eQ-3's base-32 alphabet (no D, I, O, V), grouped
// 5-5-5-5-6. setInstallModeWithWhitelist wants the key as 32 hex digits. The SGTIN's company
// prefix is not checked: a device sold under another brand carries its own.

// keyChars is eQ-3's base-32 alphabet of the printed key.
const keyChars = "0123456789ABCEFGHJKLMNPQRSTUWXYZ"

var (
	qrCode     = regexp.MustCompile(`[A-Z0-9]{4}SG([0-9A-F]{24})DLK([0-9A-F]{32})`)
	sgtinRe    = regexp.MustCompile(`^[0-9A-F]{24}$`)
	hexKeyRe   = regexp.MustCompile(`^[0-9A-F]{32}$`)
	printedKey = regexp.MustCompile(`^[0-7][` + keyChars + `]{25}$`)
)

// ErrSGTIN and ErrKey say which field of a code is no SGTIN or no device key.
var (
	ErrSGTIN = errors.New("that is no SGTIN (24 hexadecimal digits)")
	ErrKey   = errors.New("that is no device key (32 hexadecimal digits, or the 26 characters printed on the sticker)")
)

// Code is an HmIP device's SGTIN and, when given, its key as 32 hex digits.
type Code struct {
	SGTIN string `json:"sgtin"`
	Key   string `json:"-"`
}

// plain is a text as the two fields are compared in: upper case, no spaces, no dashes.
func plain(s string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\t", "", "\n", "", "\r", "").Replace(s))
}

// ParseCode reads what was typed or scanned: the whole QR text pasted into either field is
// taken as SGTIN and key; otherwise the SGTIN as typed and the key, printed or hex, or none (the
// key server's then).
func ParseCode(sgtin, key string) (Code, error) {
	for _, f := range []string{sgtin, key} {
		if m := qrCode.FindStringSubmatch(plain(f)); m != nil {
			return Code{SGTIN: m[1], Key: m[2]}, nil
		}
	}
	s, k := plain(sgtin), plain(key)
	if !sgtinRe.MatchString(s) {
		return Code{}, ErrSGTIN
	}
	if k == "" {
		return Code{SGTIN: s}, nil
	}
	hex, ok := KeyToHex(k)
	if !ok {
		return Code{}, ErrKey
	}
	return Code{SGTIN: s, Key: hex}, nil
}

// KeyToHex converts a device key from its printed form (26 characters, one big-endian base-32
// number) to 32 hex digits; a key that is 32 hex digits already stays; anything else is false.
func KeyToHex(key string) (string, bool) {
	k := plain(key)
	if hexKeyRe.MatchString(k) {
		return k, true
	}
	if !printedKey.MatchString(k) {
		return "", false
	}
	n := new(big.Int)
	for _, c := range k {
		n.Lsh(n, 5)
		n.Or(n, big.NewInt(int64(strings.IndexRune(keyChars, c))))
	}
	out := strings.ToUpper(n.Text(16))
	return strings.Repeat("0", 32-len(out)) + out, true
}
