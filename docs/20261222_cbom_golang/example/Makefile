.PHONY: setup cbom clean

setup:
	npm ci --ignore-scripts
	go install github.com/csnp/cryptoscan/cmd/cryptoscan@v1.5.0

cbom:
	mkdir -p cbom
	npx cbom -t go --no-include-formulation -o cbom/cdxgen.cdx.json .
	cryptoscan scan . --include "*.go" --format cbom --output cbom/cryptoscan.cdx.json

clean:
	rm -rf cbom
