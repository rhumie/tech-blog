# Go のコードから CBOM を出力してみる

## はじめに

先日デジタル庁が公開した「[AI 駆動開発実践ガイドブック](https://www.digital.go.jp/assets/contents/node/basic_page/field_ref_resources/e2a06143-ed29-4f1d-9c31-0f06fca67afc/d6556305/20261217_resources_standard_guidelines_guideline_01.pdf)」を読んでいたところ、CI/CD パイプラインの設定例の中に「CBOM による暗号の利用状況の把握」という項目がありました。これまで CBOM というものに馴染みがなかったので、これを機に調べてみることにしました。

この記事では、CBOM とは何かを整理したうえで、Go のサンプルコードから2つのツールで CBOM を出力し、結果を比べてみます。

## CBOM とは

CBOM（Cryptographic Bill of Materials）は、暗号部品表と呼ばれるもので、ソフトウェアがどの暗号アルゴリズムや鍵、証明書を使っているかを、機械可読な形式で一覧化したものです。

名前の似た有名なものに SBOM（Software Bill of Materials）がありますが、これは使っているライブラリとそのバージョンを記録するもので、どの暗号を使っているかまでは読み取れません。たとえば Go の標準ライブラリは全体が1つの部品として SBOM に記録され、その一部である `crypto/md5` のような個々のパッケージは記録されません。アプリケーションが MD5 を呼んでいるかどうかは、SBOM からは分かりません。

CBOM を記述するフォーマットは、SBOM でも使われる CycloneDX です。2024年4月にリリースされたバージョン 1.6 で、コンポーネントの種別に `cryptographic-asset` が加わり、暗号に関する情報を記録できるようになりました。何を記録するかは `assetType` という項目で、次の4つから選択できます。

- **algorithm**  
  MD5、AES、RSA などの暗号アルゴリズム
- **protocol**  
  TLS などのプロトコルと、そのバージョンや暗号スイート
- **certificate**  
  X.509 証明書
- **related-crypto-material**  
  鍵やトークンなど、暗号に関連するデータ

補足ですが、デジタル庁のガイドブックが挙げている CBOM の用途は2つです。1つは、各組織が定める暗号の選択基準（CRYPTREC 暗号リストなど）と照合して、基準に合わない暗号の利用を検出することです。もう1つは、耐量子計算機暗号（PQC）への移行に備えて、どのシステムがどの暗号を使っているかを把握しておくことです。

## Go で使えるツール

CBOM を生成するための専用ツールとして、[CBOMkit](https://github.com/cbomkit/cbomkit) があります。IBM Research が開発し、耐量子計算機暗号への移行を進める団体である PQCA（Post-Quantum Cryptography Alliance）に寄贈したオープンソースのツール群で、ソースコードやコンテナイメージを解析して CBOM を生成します。GitHub Actions 用の [cbomkit-action](https://github.com/cbomkit/cbomkit-action) も提供されています。

今回は Go のコードを題材にするため、まず CBOMkit が Go に対応しているかを調べたところ、直近のリリース[^1]で Go が解析対象から外されていました。2026年12月8日にリリースされた cbomkit-action v2.4.0 の [README](https://github.com/cbomkit/cbomkit-action/blob/v2.4.0/README.md) には、次のように書かれています。

> Supported values are `java`, `python`, and `csharp`; `go` is no longer supported and will be skipped with a warning.

Go の解析に使っていた SonarSource 社のアナライザはオープンソースではないライセンスで提供されていて、その再配布を避けるために外した、というのが README の説明です。1つ前の v2.3.0 までは Go に対応していたので注意が必要です。

ほかのツールを調べたところ、Go のソースコードからローカルマシン上で CBOM を出力できるツールとして次の2つが見つかりました。

| ツール                                           | 最新バージョン | 解析の方法                                     | 出力する CycloneDX |
| ------------------------------------------------ | -------------- | ---------------------------------------------- | ------------------ |
| [cdxgen](https://github.com/cdxgen/cdxgen)       | 13.11.0        | Go のコードを解析し、暗号 API の呼び出しを追う | 1.7                |
| [cryptoscan](https://github.com/csnp/cryptoscan) | 1.5.0          | 正規表現でソースコードを検索する               | 1.6                |

cdxgen は SBOM の生成ツールですが、`cbom` というコマンドで CBOM も出力できます。cryptoscan は、暗号の利用箇所を探すことに特化した単一バイナリのツールです。

## 実際に出力してみる

サンプルコードは、暗号を使う処理を `main` 関数に記述しています。CBOM の出力例を見るために、基準に合わない使い方も意図的に混ぜています。

- ハッシュ関数の MD5、SHA-1、SHA-256
- AES-256-GCM による暗号化
- bcrypt によるパスワードのハッシュ化（`golang.org/x/crypto`）
- 1024 ビットの RSA 鍵と P-256 の ECDSA 鍵の生成
- TLS 1.0 と 3DES の暗号スイートを許可した TLS の設定

<details>
<summary>サンプルコードはこちら</summary>

```go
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
```

</details>

### cdxgen

cdxgen は npm でインストールし、次のコマンドで CBOM を生成します。

```bash
npm install -D @cdxgen/cdxgen@13.11.0 --ignore-scripts
npx cbom -t go --no-include-formulation -o cbom/cdxgen.cdx.json .
```

`cbom` コマンドはデフォルトで、Git の情報や環境変数の名前といった実行環境の情報も出力に含めます。成果物として残す CBOM には不要な情報のため、`--no-include-formulation` で外しました。

コマンドを実行すると 9個の `cryptographic-asset` を含む CBOM が出力されました。

<!-- cspell:disable -->

<details>
<summary>cdxgen.cdx.json</summary>

```json
{
  "bomFormat": "CycloneDX",
  "specVersion": "1.7",
  "serialNumber": "urn:uuid:23074a8b-6abd-49b9-800a-3f8e49ee06dd",
  "version": 2,
  "metadata": {
    "timestamp": "2026-12-23T01:15:32Z",
    "tools": {
      "components": [
        { "type": "application", "name": "go", "version": "1.27.5" },
        { "type": "application", "name": "pnpm" },
        {
          "group": "@cdxgen",
          "name": "cdxgen",
          "version": "13.11.0",
          "purl": "pkg:npm/%40cdxgen/cdxgen@13.11.0",
          "type": "application",
          "bom-ref": "pkg:npm/@cdxgen/cdxgen@13.11.0",
          "publisher": "OWASP Foundation",
          "authors": [{ "name": "OWASP Foundation" }]
        }
      ]
    },
    "authors": [{ "name": "OWASP Foundation" }],
    "lifecycles": [{ "phase": "build" }],
    "component": {
      "group": "",
      "name": "github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example",
      "version": "",
      "purl": "pkg:golang/github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example",
      "bom-ref": "pkg:golang/github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example",
      "scope": "required",
      "properties": [
        { "name": "cdx:crypto:agility:callSites", "value": "0" },
        { "name": "cdx:crypto:agility:unassessedUses", "value": "6" },
        { "name": "cdx:crypto:agility:usesTotal", "value": "6" },
        {
          "name": "cdx:crypto:tls:defaultGroups",
          "value": "X25519MLKEM768,SecP256r1MLKEM768,SecP384r1MLKEM1024,secp384r1,secp521r1,x25519,secp256r1"
        },
        { "name": "cdx:crypto:tls:defaultKeyExchange", "value": "hybrid-pq" },
        { "name": "cdx:crypto:tls:defaultSource", "value": "go@>=1.27.5" },
        { "name": "cdx:go:goDirective", "value": "1.27.5" },
        { "name": "cdx:go:indirect", "value": "false" },
        { "name": "cdx:go:moduleGoVersion", "value": "1.27.5" },
        { "name": "cdx:go:resolvedToolchain", "value": "1.27.5" },
        { "name": "cdx:go:stdlibVersionSource", "value": "go-directive" },
        { "name": "cdx:golem:callGraphEdgeCount", "value": "2" },
        { "name": "cdx:golem:callGraphMode", "value": "static" },
        { "name": "cdx:golem:callGraphNodeCount", "value": "4" },
        { "name": "cdx:golem:cgoMode", "value": "disabled" },
        { "name": "cdx:golem:cgoToolchainPatched", "value": "true" },
        { "name": "cdx:golem:cgoToolchainVersion", "value": "go1.27.5" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "CSPRNG" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "TLS" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "aes" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "ecdsa" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "md5" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "rsa" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "sha-1" },
        { "name": "cdx:golem:cryptoAlgorithm", "value": "sha-256" },
        {
          "name": "cdx:golem:cryptoAlgorithms",
          "value": "CSPRNG,aes,ecdsa,md5,rsa,sha-1,sha-256"
        },
        { "name": "cdx:golem:cryptoAssetCount", "value": "7" },
        {
          "name": "cdx:golem:cryptoFinding",
          "value": "GOLEM-CRYPTO-TLS-LEGACY-VERSION"
        },
        { "name": "cdx:golem:cryptoFinding", "value": "GOLEM-CRYPTO-WEAK-MD5" },
        {
          "name": "cdx:golem:cryptoFinding",
          "value": "GOLEM-CRYPTO-WEAK-SHA1"
        },
        { "name": "cdx:golem:cryptoFindingCount", "value": "3" },
        { "name": "cdx:golem:cryptoFindingSeverity", "value": "high" },
        { "name": "cdx:golem:cryptoLibraryCount", "value": "11" },
        { "name": "cdx:golem:cryptoMaterialCount", "value": "2" },
        { "name": "cdx:golem:cryptoMaterialTypes", "value": "private-key" },
        { "name": "cdx:golem:cryptoOperationCount", "value": "13" },
        { "name": "cdx:golem:cryptoOperationType", "value": "encrypt/decrypt" },
        { "name": "cdx:golem:cryptoOperationType", "value": "hash" },
        { "name": "cdx:golem:cryptoOperationType", "value": "key-generation" },
        { "name": "cdx:golem:cryptoOperationType", "value": "random" },
        { "name": "cdx:golem:cryptoOperationType", "value": "use" },
        { "name": "cdx:golem:cryptoProtocolCount", "value": "2" },
        { "name": "cdx:golem:cryptoProtocols", "value": "tls" },
        { "name": "cdx:golem:dataFlowCallGraphMode", "value": "static" },
        { "name": "cdx:golem:dataFlowMode", "value": "none" },
        { "name": "cdx:golem:dataFlowPacks", "value": "all" },
        { "name": "cdx:golem:declarationCount", "value": "1" },
        { "name": "cdx:golem:fileCount", "value": "1" },
        { "name": "cdx:golem:goDirectiveVersion", "value": "1.27.5" },
        { "name": "cdx:golem:goVersion", "value": "1.27.5" },
        { "name": "cdx:golem:importCount", "value": "13" },
        { "name": "cdx:golem:includeAllFlows", "value": "false" },
        { "name": "cdx:golem:licenseFileModuleCount", "value": "1" },
        { "name": "cdx:golem:mainModule", "value": "true" },
        { "name": "cdx:golem:moduleCount", "value": "2" },
        {
          "name": "cdx:golem:modulePath",
          "value": "github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example"
        },
        { "name": "cdx:golem:noRecurse", "value": "false" },
        { "name": "cdx:golem:packageCount", "value": "1" },
        { "name": "cdx:golem:runtimeUsageCount", "value": "2" },
        {
          "name": "cdx:golem:securitySignalCategories",
          "value": "tls,weak-crypto"
        },
        { "name": "cdx:golem:securitySignalCategory", "value": "tls" },
        { "name": "cdx:golem:securitySignalCategory", "value": "weak-crypto" },
        { "name": "cdx:golem:securitySignalCount", "value": "7" },
        {
          "name": "cdx:golem:securitySignalSeverities",
          "value": "high,medium"
        },
        { "name": "cdx:golem:securitySignalSeverity", "value": "high" },
        { "name": "cdx:golem:securitySignalSeverity", "value": "medium" },
        { "name": "cdx:golem:toolVersion", "value": "4.6.0" },
        { "name": "cdx:golem:usageCount", "value": "2" }
      ],
      "type": "application",
      "tags": ["crypto", "crypto-generate"]
    },
    "properties": [
      { "name": "cdx:bom:componentNamespaces", "value": "golang.org/x" },
      { "name": "cdx:bom:componentSrcFiles", "value": "go.mod" },
      { "name": "cdx:bom:componentTypes", "value": "golang" }
    ]
  },
  "components": [
    {
      "group": "",
      "name": "golang.org/x/crypto",
      "version": "v0.62.0",
      "scope": "required",
      "hashes": [
        {
          "alg": "SHA-256",
          "content": "7e77c119e0d333b00b798a28f3c55b024b2829f5ac70e6c23a252f22601bc19a"
        }
      ],
      "licenses": [
        {
          "license": {
            "id": "BSD-3-Clause",
            "text": {
              "contentType": "text/plain",
              "content": "Copyright 2009 The Go Authors.\n\nRedistribution and use in source and binary forms, with or without\nmodification, are permitted provided that the following conditions are\nmet:\n\n   * Redistributions of source code must retain the above copyright\nnotice, this list of conditions and the following disclaimer.\n   * Redistributions in binary form must reproduce the above\ncopyright notice, this list of conditions and the following disclaimer\nin the documentation and/or other materials provided with the\ndistribution.\n   * Neither the name of Google LLC nor the names of its\ncontributors may be used to endorse or promote products derived from\nthis software without specific prior written permission.\n\nTHIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS\n\"AS IS\" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT\nLIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR\nA PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT\nOWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,\nSPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT\nLIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,\nDATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY\nTHEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT\n(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE\nOF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.\n"
            },
            "url": "https://opensource.org/licenses/BSD-3-Clause",
            "properties": [
              { "name": "cdx:license:category", "value": "Permissive" },
              { "name": "cdx:license:foss", "value": "true" },
              { "name": "cdx:license:osiApproved", "value": "true" },
              { "name": "cdx:license:fsfLibre", "value": "true" },
              { "name": "cdx:license:deprecated", "value": "false" }
            ]
          }
        }
      ],
      "purl": "pkg:golang/golang.org/x/crypto@v0.62.0",
      "type": "library",
      "bom-ref": "pkg:golang/golang.org/x/crypto@v0.62.0",
      "properties": [
        { "name": "cdx:crypto:pqc:libraryHasPqApi", "value": "true" },
        { "name": "cdx:crypto:pqc:libraryReadyFrom", "value": "0.38.0" },
        { "name": "cdx:crypto:pqc:librarySource", "value": "x/crypto@0.38.0" },
        {
          "name": "cdx:crypto:pqc:libraryVersionSource",
          "value": "component-version"
        },
        { "name": "cdx:crypto:ssh:defaultHybridPq", "value": "true" },
        {
          "name": "cdx:crypto:ssh:defaultKeyExchange",
          "value": "mlkem768x25519-sha256"
        },
        {
          "name": "cdx:crypto:ssh:defaultSource",
          "value": "x/crypto/ssh@>=0.38.0"
        },
        {
          "name": "cdx:go:creation_time",
          "value": "2026-12-15 17:53:12 +0000 UTC"
        },
        { "name": "cdx:go:indirect", "value": "false" },
        { "name": "cdx:go:moduleGoVersion", "value": "1.26.0" },
        { "name": "cdx:golem:goVersion", "value": "1.26.0" },
        { "name": "cdx:golem:importAliasKind", "value": "default" },
        { "name": "cdx:golem:importDirect", "value": "true" },
        { "name": "cdx:golem:importOccurrenceCount", "value": "1" },
        { "name": "cdx:golem:licenseFileCount", "value": "1" },
        { "name": "cdx:golem:licenseFiles", "value": "LICENSE" },
        { "name": "cdx:golem:modulePath", "value": "golang.org/x/crypto" },
        {
          "name": "cdx:golem:occurrenceEvidenceKinds",
          "value": "import,symbolCall,symbolReference"
        },
        { "name": "cdx:golem:runtimeUsageCount", "value": "3" },
        { "name": "cdx:golem:symbolCallOccurrenceCount", "value": "1" },
        { "name": "cdx:golem:symbolKind", "value": "constant" },
        { "name": "cdx:golem:symbolKind", "value": "function" },
        { "name": "cdx:golem:symbolReferenceOccurrenceCount", "value": "1" },
        { "name": "cdx:golem:testOnly", "value": "false" },
        { "name": "cdx:golem:usageKind", "value": "selector" },
        { "name": "cdx:golem:usageScope", "value": "runtime" },
        { "name": "cdx:golem:usageScopes", "value": "runtime" },
        { "name": "cdx:license:category", "value": "Permissive" },
        { "name": "internal:SrcFile", "value": "go.mod" }
      ],
      "evidence": {
        "identity": [
          {
            "field": "purl",
            "confidence": 0.7,
            "methods": [
              {
                "technique": "manifest-analysis",
                "confidence": 0.7,
                "value": "go.mod"
              }
            ],
            "concludedValue": "go.mod"
          }
        ],
        "occurrences": [
          { "location": "main.go", "line": 19 },
          { "location": "main.go", "line": 50 }
        ],
        "callstack": {
          "frames": [
            {
              "package": "github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example",
              "module": "static",
              "function": "github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example.main",
              "line": 50,
              "column": 42,
              "fullFilename": "main.go"
            },
            {
              "package": "golang.org/x/crypto/bcrypt",
              "module": "function",
              "function": "golang.org/x/crypto/bcrypt.GenerateFromPassword",
              "line": 95,
              "column": 6,
              "fullFilename": "golang.org/x/crypto@v0.62.0/bcrypt/bcrypt.go"
            }
          ]
        }
      },
      "tags": ["crypto"]
    },
    {
      "group": "",
      "name": "stdlib",
      "version": "v1.27.5",
      "licenses": [
        {
          "license": {
            "id": "BSD-3-Clause",
            "url": "https://opensource.org/licenses/BSD-3-Clause",
            "properties": [
              { "name": "cdx:license:category", "value": "Permissive" },
              { "name": "cdx:license:foss", "value": "true" },
              { "name": "cdx:license:osiApproved", "value": "true" },
              { "name": "cdx:license:fsfLibre", "value": "true" },
              { "name": "cdx:license:deprecated", "value": "false" }
            ]
          }
        }
      ],
      "cpe": "cpe:2.3:a:golang:go:1.27.5:*:*:*:*:*:*:*",
      "type": "library",
      "bom-ref": "pkg:golang/stdlib@v1.27.5",
      "properties": [
        { "name": "cdx:crypto:pqc:libraryHasPqApi", "value": "true" },
        { "name": "cdx:crypto:pqc:libraryReadyFrom", "value": "1.24" },
        { "name": "cdx:crypto:pqc:librarySource", "value": "go@1.24" },
        {
          "name": "cdx:crypto:pqc:libraryVersionSource",
          "value": "go-directive"
        },
        { "name": "cdx:license:category", "value": "Permissive" }
      ]
    },
    {
      "type": "cryptographic-asset",
      "name": "AES",
      "bom-ref": "crypto/algorithm/AES@2.16.840.1.101.3.4.1",
      "description": "NIST Algorithm",
      "cryptoProperties": {
        "assetType": "algorithm",
        "oid": "2.16.840.1.101.3.4.1",
        "algorithmProperties": {
          "primitive": "block-cipher",
          "algorithmFamily": "AES"
        }
      },
      "properties": [
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:35:16" },
        { "name": "cdx:golem:crypto:strength", "value": "strong" },
        { "name": "cdx:golem:crypto:symbol", "value": "crypto/aes.NewCipher" },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 35,
            "offset": 16,
            "symbol": "crypto/aes.NewCipher"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "ECDSA",
      "bom-ref": "crypto/algorithm/EC@1.2.840.10045.2.1",
      "description": "signature algorithm detected by golem",
      "cryptoProperties": {
        "assetType": "algorithm",
        "oid": "1.2.840.10045.2.1",
        "algorithmProperties": {
          "primitive": "signature",
          "algorithmFamily": "ECDSA",
          "nistQuantumSecurityLevel": 0
        }
      },
      "properties": [
        {
          "name": "cdx:crypto:pqc:class",
          "value": "quantum-vulnerable-signature"
        },
        { "name": "cdx:crypto:pqc:deprecatedAfter", "value": "2030" },
        { "name": "cdx:crypto:pqc:disallowedAfter", "value": "2035" },
        { "name": "cdx:crypto:pqc:replacement", "value": "ML-DSA-65" },
        {
          "name": "cdx:crypto:pqc:replacementApi",
          "value": "mldsa.GenerateKey(mldsa.MLDSA65())"
        },
        {
          "name": "cdx:crypto:pqc:replacementMinRuntime",
          "value": "go@1.27.0"
        },
        {
          "name": "cdx:crypto:pqc:source",
          "value": "NIST IR 8547 Table 2 (quantum-vulnerable digital signature algorithms): ECDSA and RSA at >= 112 bits, EdDSA at >= 128 bits of classical security strength [FIPS186]; the SM2 rows are not in Table 2 but section 4.1.1 governs them all the same: a public-key signature over a pre-quantum public key is deprecated after 2030 and disallowed after 2035"
        },
        {
          "name": "cdx:crypto:pqc:transition",
          "value": "Deprecated after 2030; disallowed after 2035"
        },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:61:19" },
        { "name": "cdx:golem:crypto:strength", "value": "strong" },
        {
          "name": "cdx:golem:crypto:symbol",
          "value": "crypto/ecdsa.GenerateKey"
        },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 61,
            "offset": 19,
            "symbol": "crypto/ecdsa.GenerateKey"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "MD5",
      "bom-ref": "crypto/algorithm/MD5@1.2.840.113549.2.5",
      "description": "Rivest, Shamir and Adleman (RSA) algorithm coupled with an Message Digest #5 (MD5) algorithm",
      "cryptoProperties": {
        "assetType": "algorithm",
        "oid": "1.2.840.113549.2.5",
        "algorithmProperties": {
          "primitive": "hash",
          "algorithmFamily": "MD5",
          "nistQuantumSecurityLevel": 0
        }
      },
      "properties": [
        { "name": "cdx:crypto:cnsa:status", "value": "outside-cnsa" },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:26:30" },
        { "name": "cdx:golem:crypto:strength", "value": "weak" },
        { "name": "cdx:golem:crypto:symbol", "value": "crypto/md5.Sum" },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 26,
            "offset": 30,
            "symbol": "crypto/md5.Sum"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "RSA",
      "bom-ref": "crypto/algorithm/RSA@1.2.840.113549.1.1.1",
      "description": "X.500 algorithms.  Ambiguous, since no padding rules specified",
      "cryptoProperties": {
        "assetType": "algorithm",
        "oid": "1.2.840.113549.1.1.1",
        "algorithmProperties": {
          "primitive": "pke",
          "nistQuantumSecurityLevel": 0
        }
      },
      "properties": [
        {
          "name": "cdx:crypto:pqc:class",
          "value": "quantum-vulnerable-public-key"
        },
        { "name": "cdx:crypto:pqc:deprecatedAfter", "value": "2030" },
        { "name": "cdx:crypto:pqc:disallowedAfter", "value": "2035" },
        {
          "name": "cdx:crypto:pqc:replacement",
          "value": "ML-KEM-768 (key establishment) or ML-DSA-65 (signatures)"
        },
        {
          "name": "cdx:crypto:pqc:source",
          "value": "NIST IR 8547 Table 2 (ECDSA, RSA [FIPS186]) and Table 4 (elliptic-curve DH and MQV [SP80056A], RSA [SP80056B]): the key algorithm alone does not say which use applies, and both tables give the same transition"
        },
        {
          "name": "cdx:crypto:pqc:transition",
          "value": "Deprecated after 2030; disallowed after 2035"
        },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:57:17" },
        { "name": "cdx:golem:crypto:strength", "value": "acceptable" },
        {
          "name": "cdx:golem:crypto:symbol",
          "value": "crypto/rsa.GenerateKey"
        },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 57,
            "offset": 17,
            "symbol": "crypto/rsa.GenerateKey"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "SHA-1",
      "bom-ref": "crypto/algorithm/SHA-1@1.3.14.3.2.26",
      "description": "SHA-1 secure hash standard (OIW)",
      "cryptoProperties": {
        "assetType": "algorithm",
        "oid": "1.3.14.3.2.26",
        "algorithmProperties": {
          "primitive": "hash",
          "algorithmFamily": "SHA-1",
          "nistQuantumSecurityLevel": 0
        }
      },
      "properties": [
        { "name": "cdx:crypto:cnsa:status", "value": "outside-cnsa" },
        { "name": "cdx:crypto:pqc:class", "value": "hash-sha1" },
        { "name": "cdx:crypto:pqc:disallowedAfter", "value": "2030" },
        {
          "name": "cdx:crypto:pqc:source",
          "value": "NIST IR 8547 Table 8 (hash functions and XOFs), footnote 4"
        },
        {
          "name": "cdx:crypto:pqc:transition",
          "value": "Currently deprecated for all remaining technical applications; disallowed for use in FIPS-validated cryptographic modules after 2030"
        },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:27:30" },
        { "name": "cdx:golem:crypto:strength", "value": "weak" },
        { "name": "cdx:golem:crypto:symbol", "value": "crypto/sha1.Sum" },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 27,
            "offset": 30,
            "symbol": "crypto/sha1.Sum"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "SHA-256",
      "bom-ref": "crypto/algorithm/SHA-256@2.16.840.1.101.3.4.2.1",
      "description": "NIST Algorithm",
      "cryptoProperties": {
        "assetType": "algorithm",
        "oid": "2.16.840.1.101.3.4.2.1",
        "algorithmProperties": {
          "primitive": "hash",
          "algorithmFamily": "SHA-2",
          "nistQuantumSecurityLevel": 2
        }
      },
      "properties": [
        { "name": "cdx:crypto:cnsa:status", "value": "outside-cnsa" },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:28:30" },
        { "name": "cdx:golem:crypto:strength", "value": "strong" },
        { "name": "cdx:golem:crypto:symbol", "value": "crypto/sha256.Sum256" },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 28,
            "offset": 30,
            "symbol": "crypto/sha256.Sum256"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "TLS",
      "bom-ref": "crypto/protocol/TLS@tls",
      "description": "Cryptographic protocol detected by golem source analysis",
      "cryptoProperties": {
        "assetType": "protocol",
        "protocolProperties": { "type": "tls" }
      },
      "properties": [
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:69:13" },
        { "name": "cdx:golem:crypto:symbol", "value": "crypto/tls.Config" },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 69,
            "offset": 13,
            "symbol": "crypto/tls.Config"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "TLS",
      "bom-ref": "crypto/protocol/tls-site/main.go%3A69%3A13",
      "description": "Cryptographic protocol detected by golem source analysis",
      "cryptoProperties": {
        "assetType": "protocol",
        "protocolProperties": {
          "type": "tls",
          "version": "1.0",
          "cipherSuites": [
            { "name": "TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384" },
            { "name": "TLS_RSA_WITH_3DES_EDE_CBC_SHA" }
          ]
        }
      },
      "properties": [
        { "name": "cdx:crypto:sourceLocation", "value": "main.go:69:13" },
        { "name": "cdx:crypto:tls:configSource", "value": "golem" },
        { "name": "cdx:crypto:tls:minVersion", "value": "1.0" },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:69:13" },
        { "name": "cdx:golem:crypto:symbol", "value": "crypto/tls.Config" },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" },
        { "name": "cdx:golem:tls:minVersionSource", "value": "constant" },
        { "name": "cdx:golem:tls:suitesSource", "value": "constant" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 69,
            "offset": 13,
            "symbol": "crypto/tls.Config"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    },
    {
      "type": "cryptographic-asset",
      "name": "private-key",
      "bom-ref": "crypto/material/private-key@private-key",
      "description": "Related cryptographic material indicator detected by golem source analysis; raw values are not emitted",
      "cryptoProperties": {
        "assetType": "related-crypto-material",
        "relatedCryptoMaterialProperties": { "type": "private-key" }
      },
      "properties": [
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:57:17" },
        { "name": "cdx:golem:crypto:sourceLocation", "value": "main.go:61:19" },
        {
          "name": "cdx:golem:crypto:symbol",
          "value": "crypto/rsa.GenerateKey"
        },
        { "name": "cdx:golem:crypto:usageScope", "value": "runtime" }
      ],
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 57,
            "offset": 17,
            "symbol": "crypto/rsa.GenerateKey"
          },
          {
            "location": "main.go",
            "line": 61,
            "offset": 19,
            "symbol": "crypto/ecdsa.GenerateKey"
          }
        ]
      },
      "tags": ["cryptographic-asset"]
    }
  ],
  "dependencies": [
    {
      "ref": "pkg:golang/github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example",
      "dependsOn": [
        "pkg:golang/golang.org/x/crypto@v0.62.0",
        "pkg:golang/stdlib@v1.27.5"
      ],
      "provides": [
        "crypto/algorithm/AES@2.16.840.1.101.3.4.1",
        "crypto/algorithm/EC@1.2.840.10045.2.1",
        "crypto/algorithm/MD5@1.2.840.113549.2.5",
        "crypto/algorithm/RSA@1.2.840.113549.1.1.1",
        "crypto/algorithm/SHA-1@1.3.14.3.2.26",
        "crypto/algorithm/SHA-256@2.16.840.1.101.3.4.2.1",
        "crypto/material/private-key@private-key",
        "crypto/protocol/TLS@tls",
        "crypto/protocol/tls-site/main.go%3A69%3A13"
      ]
    },
    { "ref": "pkg:golang/golang.org/x/crypto@v0.62.0", "dependsOn": [] },
    { "ref": "pkg:golang/stdlib@v1.27.5", "dependsOn": [] }
  ],
  "annotations": [
    {
      "bom-ref": "metadata-annotations",
      "subjects": [
        "pkg:golang/github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example"
      ],
      "annotator": {
        "component": {
          "group": "@cdxgen",
          "name": "cdxgen",
          "version": "13.11.0",
          "purl": "pkg:npm/%40cdxgen/cdxgen@13.11.0",
          "type": "application",
          "bom-ref": "pkg:npm/@cdxgen/cdxgen@13.11.0",
          "publisher": "OWASP Foundation",
          "authors": [{ "name": "OWASP Foundation" }]
        }
      },
      "timestamp": "2026-12-23T01:15:32Z",
      "text": "This Cryptography Bill-of-Materials (CBOM) document was created on Wednesday, December 23, 2026. The xBOM tools used are: go, pnpm, and cdxgen. The data was captured during the build lifecycle phase. The document describes an application named 'github.com/rhumie/tech-blog/docs/20261222_cbom_golang/example'. There are 9 cryptographic assets listed under components in this CBOM. There are 11 components. The package type in this CBOM is golang with a single purl namespace 'golang.org/x' described under components. The components were identified from the source files: go.mod."
    }
  ],
  "citations": [
    {
      "expressions": ["$.components"],
      "attributedTo": "pkg:npm/@cdxgen/cdxgen@13.11.0",
      "note": "Component inventory collected by cdxgen 13.11.0.",
      "timestamp": "2026-12-23T01:15:28Z"
    }
  ]
}
```

</details>

<!-- cspell:enable -->

このうち MD5 のコンポーネントから主な項目を抜き出して見てみましょう。

```json
{
  "type": "cryptographic-asset",
  "name": "MD5",
  "bom-ref": "crypto/algorithm/MD5@1.2.840.113549.2.5",
  "cryptoProperties": {
    "assetType": "algorithm",
    "oid": "1.2.840.113549.2.5",
    "algorithmProperties": {
      "primitive": "hash",
      "algorithmFamily": "MD5",
      "nistQuantumSecurityLevel": 0
    }
  },
  "evidence": {
    "occurrences": [
      {
        "location": "main.go",
        "line": 26,
        "offset": 30,
        "symbol": "crypto/md5.Sum"
      }
    ]
  }
}
```

`evidence.occurrences` に、MD5 を呼んでいるファイルと行番号、呼び出している関数が記録されています。

### cryptoscan

cryptoscan は Go でつくられているので、`go install` でインストールできます。`--include` で対象を Go のファイルに絞り、コマンドを実行してみます。

```bash
go install github.com/csnp/cryptoscan/cmd/cryptoscan@v1.5.0
cryptoscan scan . --include "*.go" --format cbom --output cbom/cryptoscan.cdx.json
```

結果として5個の `cryptographic-asset` が出力されました。

<!-- cspell:disable -->

<details>
<summary>cryptoscan.cdx.json</summary>

```json
{
  "bomFormat": "CycloneDX",
  "specVersion": "1.6",
  "serialNumber": "urn:uuid:e73635b9-a056-4a6a-8f49-a11c47b07121",
  "version": 1,
  "metadata": {
    "timestamp": "2026-12-23T01:15:32Z",
    "tools": [
      {
        "vendor": "CSNP",
        "name": "CryptoScan",
        "version": "v1.5.0"
      }
    ],
    "component": {
      "type": "cryptographic-asset",
      "bom-ref": "crypto-inventory-summary",
      "name": "Cryptographic Inventory Summary",
      "description": "Migration Readiness: 6.0% (CRITICAL)"
    }
  },
  "components": [
    {
      "type": "cryptographic-asset",
      "bom-ref": "crypto-md5-0",
      "name": "MD5",
      "description": "MD5 detected. MD5 is cryptographically broken with practical collision attacks.",
      "cryptoProperties": {
        "assetType": "algorithm",
        "algorithmProperties": {
          "primitive": "hash"
        }
      },
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 26,
            "symbol": "md5"
          },
          {
            "location": "main.go",
            "line": 10,
            "symbol": "md5"
          }
        ]
      }
    },
    {
      "type": "cryptographic-asset",
      "bom-ref": "crypto-rsa-1",
      "name": "RSA",
      "description": "RSA algorithm detected. RSA is vulnerable to Shor's algorithm and will be broken by cryptographically relevant quantum computers.",
      "cryptoProperties": {
        "assetType": "algorithm",
        "algorithmProperties": {
          "primitive": "pke"
        },
        "oid": "1.2.840.113549.1.1.1"
      },
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 57,
            "symbol": "rsa"
          },
          {
            "location": "main.go",
            "line": 12,
            "symbol": "rsa"
          }
        ]
      }
    },
    {
      "type": "cryptographic-asset",
      "bom-ref": "crypto-ecc-2",
      "name": "ECC",
      "description": "Elliptic curve cryptography detected. ECC is vulnerable to Shor's algorithm on quantum computers.",
      "cryptoProperties": {
        "assetType": "algorithm",
        "algorithmProperties": {
          "primitive": "other"
        }
      },
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 61,
            "symbol": "ecdsa"
          },
          {
            "location": "main.go",
            "line": 8,
            "symbol": "ecdsa"
          }
        ]
      }
    },
    {
      "type": "cryptographic-asset",
      "bom-ref": "crypto-sha-1-3",
      "name": "SHA-1",
      "description": "SHA-1 detected. SHA-1 has practical collision attacks (SHAttered) and is deprecated.",
      "cryptoProperties": {
        "assetType": "algorithm",
        "algorithmProperties": {
          "primitive": "hash"
        }
      },
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 13,
            "symbol": "sha1"
          },
          {
            "location": "main.go",
            "line": 27,
            "symbol": "sha1"
          }
        ]
      }
    },
    {
      "type": "cryptographic-asset",
      "bom-ref": "crypto-bcrypt-4",
      "name": "bcrypt",
      "description": "bcrypt detected. Industry-standard password hashing function.",
      "cryptoProperties": {
        "assetType": "algorithm",
        "algorithmProperties": {
          "primitive": "kdf"
        }
      },
      "evidence": {
        "occurrences": [
          {
            "location": "main.go",
            "line": 50,
            "symbol": "bcrypt"
          },
          {
            "location": "main.go",
            "line": 19,
            "symbol": "bcrypt"
          }
        ]
      }
    }
  ]
}
```

</details>

<!-- cspell:enable -->

### 結果の比較

サンプルに入れた暗号が2つのツールの CBOM に出力されたかどうかを、暗号ごとにまとめます。

| サンプルに入れた暗号 | cdxgen                         | cryptoscan             |
| -------------------- | ------------------------------ | ---------------------- |
| MD5                  | あり                           | あり                   |
| SHA-1                | あり                           | あり                   |
| SHA-256              | あり                           | なし                   |
| AES-256-GCM          | AES として（鍵長とモードなし） | なし                   |
| bcrypt               | なし                           | あり                   |
| RSA（1024 ビット）   | RSA として（鍵長なし）         | RSA として（鍵長なし） |
| ECDSA（P-256）       | ECDSA として（曲線なし）       | ECC として             |
| TLS 1.0 の許可       | あり                           | なし                   |
| 3DES の暗号スイート  | あり                           | なし                   |

同じコードを対象にしても、2つのツールの出力は異なる結果になりました。原因を調べたところ、次のような理由が考えられます。

- ツールの目的によりデフォルトの出力が絞り込まれています。cryptoscan は PQC への移行を目的にしたツールで、移行の必要がない AES と SHA-2 は検出しても出力から省きます。`--include-quantum-safe` を付けて実行し直すと、どちらも CBOM に出力されました。検出自体はできているので、表では「デフォルトではなし」としています。

- ツールによって解析方法が異なります。cdxgen は暗号 API の呼び出しを解析するので、`tls.Config` に設定した最小バージョンや暗号スイートの値まで読み取ります。cryptoscan は正規表現でアルゴリズムの名前を探すので、この設定は拾えません。その代わり、`import` の行も出現箇所として数えます。cdxgen が bcrypt を出力しなかったのは、Go の解析エンジンである golem が `golang.org/x/crypto` のパッケージをライブラリとして記録するだけで、アルゴリズムとしては出力しないためです。

- どちらのツールも、関数に渡した値までは記録しません。RSA の鍵長は `rsa.GenerateKey` の引数で決まりますが、記録されるのは呼び出しがあることだけです。CycloneDX のスキーマには鍵長やモード、楕円曲線を書く項目があるのに、今回の出力では埋まっていませんでした。cdxgen をデータフロー解析つきの `--deep` で実行しても結果は同様でした。

鍵長が記録されないので、CBOM だけでは 1024 ビットの RSA 鍵を見つけられません。デジタル庁のガイドブックが「CBOM の作成を自動化するツールは発展途上であるため、SAST のルール（危殆化した暗号の利用の検出）と組み合わせて用いることが望ましい」としているのは、こうした状況を踏まえたものと読めます。

## おわりに

Go のサンプルコードを題材に、cdxgen と cryptoscan の2つのツールで CBOM を出力してみました。同じコードでもツールによって出力される内容は異なり、鍵長のようにどちらの CBOM にも記録されない情報もありました。ガイドブックに書かれているとおり、ツールはまだ発展途上のようです。

一方で、どの暗号をどのファイルの何行目で使っているかは、コマンド1つで一覧にできました。2026年の秋以降、国内では不正アクセスや情報漏えいの公表が相次いでいて、自分たちのシステムのセキュリティを見直す機会も増えています。その一環として、まずは自分のプロジェクトで CBOM を出力して、どのような暗号が使われているかを確認してみると良いでしょう。

この記事で動かしたサンプルコードは [GitHub](https://github.com/rhumie/tech-blog/tree/main/docs/20261222_cbom_golang/example) で公開しています。

[^1]: 2026年12月23日時点の最新バージョンは v2.4.0 です。
