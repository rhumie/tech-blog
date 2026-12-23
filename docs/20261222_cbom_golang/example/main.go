// CBOM の出力例を見るためのサンプル。
// 基準に合わない暗号の使い方を意図的に含めている。
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"log"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	data := []byte("hello")

	// 1. ハッシュ関数
	fmt.Printf("MD5:     %x\n", md5.Sum(data))
	fmt.Printf("SHA-1:   %x\n", sha1.Sum(data))
	fmt.Printf("SHA-256: %x\n", sha256.Sum256(data))

	// 2. AES-256-GCM による暗号化
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		log.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		log.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		log.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("AES-GCM: %x\n", gcm.Seal(nil, nonce, data, nil))

	// 3. bcrypt によるパスワードのハッシュ化
	hash, err := bcrypt.GenerateFromPassword(data, bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("bcrypt:  %s\n", hash)

	// 4. 1024 ビットの RSA 鍵と P-256 の ECDSA 鍵
	rsaKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		log.Fatal(err)
	}
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("RSA:     %d bits\n", rsaKey.N.BitLen())
	fmt.Printf("ECDSA:   %s\n", ecdsaKey.Curve.Params().Name)

	// 5. TLS 1.0 まで許可し、3DES の暗号スイートを含む設定
	config := &tls.Config{
		MinVersion: tls.VersionTLS10,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_RSA_WITH_3DES_EDE_CBC_SHA,
		},
	}
	fmt.Printf("TLS:     min version 0x%04x\n", config.MinVersion)
}
