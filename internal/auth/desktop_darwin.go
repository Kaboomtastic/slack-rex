//go:build darwin

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

// DesktopImport holds raw session tokens + cookie imported from the local macOS Slack app.
type DesktopImport struct {
	Tokens []string
	Cookie string
}

// ImportFromSlackDesktop reads xoxc tokens from Slack's local LevelDB storage and
// decrypts the `d` cookie using macOS Keychain ("Slack Safe Storage").
func ImportFromSlackDesktop() (DesktopImport, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DesktopImport{}, err
	}
	candidates := []string{
		filepath.Join(home, "Library", "Application Support", "Slack"),
		filepath.Join(home, "Library", "Containers", "com.tinyspeck.slackmacgap", "Data", "Library", "Application Support", "Slack"),
	}

	var slackDir string
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "Cookies")); err == nil {
			slackDir = dir
			break
		}
	}
	if slackDir == "" {
		return DesktopImport{}, errors.New("could not locate local Slack app data directory (is Slack signed in on this Mac?)")
	}

	tokens, err := scanLevelDBTokens(filepath.Join(slackDir, "Local Storage", "leveldb"))
	if err != nil {
		return DesktopImport{}, err
	}
	if len(tokens) == 0 {
		return DesktopImport{}, errors.New("no xoxc workspace tokens found in Slack local storage")
	}

	cookie, err := readSlackDesktopCookie(filepath.Join(slackDir, "Cookies"))
	if err != nil {
		return DesktopImport{}, err
	}

	return DesktopImport{
		Tokens: tokens,
		Cookie: cookie,
	}, nil
}

func scanLevelDBTokens(leveldbDir string) ([]string, error) {
	entries, err := os.ReadDir(leveldbDir)
	if err != nil {
		return nil, fmt.Errorf("read Slack leveldb: %w", err)
	}
	type fileWithMod struct {
		path string
		mod  int64
	}
	var files []fileWithMod
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".ldb" && ext != ".log" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileWithMod{
			path: filepath.Join(leveldbDir, e.Name()),
			mod:  info.ModTime().UnixNano(),
		})
	}
	// Newest files first so fresh tokens take priority.
	sort.Slice(files, func(i, j int) bool { return files[i].mod > files[j].mod })

	seen := make(map[string]bool)
	var tokens []string
	for _, f := range files {
		data, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		matches := reXoxc.FindAllString(string(data), -1)
		for _, tok := range matches {
			if len(tok) < 20 || seen[tok] {
				continue
			}
			seen[tok] = true
			tokens = append(tokens, tok)
		}
	}
	return tokens, nil
}

func readSlackDesktopCookie(cookiesPath string) (string, error) {
	// Copy to a temp file so we never contend with Slack's open SQLite lock.
	tmpDir, err := os.MkdirTemp("", "slack-rex-cookie-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	dst := filepath.Join(tmpDir, "Cookies")
	if err := copyFile(cookiesPath, dst); err != nil {
		return "", fmt.Errorf("copy Slack Cookies DB: %w", err)
	}
	// Copy WAL/SHM sidecars if present so uncommitted writes are visible.
	_ = copyFile(cookiesPath+"-wal", dst+"-wal")
	_ = copyFile(cookiesPath+"-shm", dst+"-shm")

	db, err := sql.Open("sqlite", "file:"+dst+"?mode=ro")
	if err != nil {
		return "", fmt.Errorf("open Slack Cookies DB: %w", err)
	}
	defer db.Close()

	var plainVal string
	var encVal []byte
	err = db.QueryRow(`
		SELECT value, encrypted_value
		FROM cookies
		WHERE (host_key = '.slack.com' OR host_key = 'app.slack.com' OR host_key LIKE '%.slack.com')
		  AND name = 'd'
		ORDER BY creation_utc DESC
		LIMIT 1
	`).Scan(&plainVal, &encVal)
	if err != nil {
		return "", fmt.Errorf("find Slack 'd' cookie: %w", err)
	}

	if strings.HasPrefix(plainVal, "xoxd-") {
		return NormalizeCookie(plainVal)
	}
	if len(encVal) == 0 {
		return "", errors.New("Slack 'd' cookie is empty")
	}

	secret, err := readSlackSafeStorageKey()
	if err != nil {
		return "", err
	}
	return decryptChromiumCookie(encVal, secret)
}

func readSlackSafeStorageKey() (string, error) {
	// Try both standard Slack Keychain service names.
	for _, svc := range []string{"Slack Safe Storage", "Slack App Store Safe Storage"} {
		cmd := exec.Command("/usr/bin/security", "find-generic-password", "-s", svc, "-w")
		out, err := cmd.Output()
		if err == nil {
			if s := strings.TrimSpace(string(out)); s != "" {
				return s, nil
			}
		}
	}
	return "", errors.New("could not read 'Slack Safe Storage' from macOS Keychain (click Allow if macOS prompted)")
}

func decryptChromiumCookie(encVal []byte, password string) (string, error) {
	raw := encVal
	if len(raw) > 3 && (string(raw[:3]) == "v10" || string(raw[:3]) == "v11") {
		raw = raw[3:]
	}
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return "", errors.New("invalid encrypted cookie length")
	}

	key, err := pbkdf2.Key(sha1.New, password, []byte("saltysalt"), 1003, 16)
	if err != nil {
		return "", fmt.Errorf("derive cookie key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	iv := []byte("                ") // 16 ASCII spaces (Chromium macOS convention)
	plain := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, raw)

	// Strip PKCS#7 padding if valid.
	pad := int(plain[len(plain)-1])
	if pad > 0 && pad <= aes.BlockSize && pad <= len(plain) {
		validPad := true
		for i := len(plain) - pad; i < len(plain); i++ {
			if int(plain[i]) != pad {
				validPad = false
				break
			}
		}
		if validPad {
			plain = plain[:len(plain)-pad]
		}
	}

	// Index lookup handles both Chromium DB <24 (direct xoxd-) and >=24 (32-byte SHA-256 binary prefix).
	plainStr := string(plain)
	idx := strings.Index(plainStr, "xoxd-")
	if idx == -1 {
		return "", errors.New("decrypted Slack cookie did not contain an xoxd- token")
	}
	return NormalizeCookie(plainStr[idx:])
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
