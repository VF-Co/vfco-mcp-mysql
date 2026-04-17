MODULE := vfco-mcp-mysql
BINARY := vfco-mcp-mysql

.PHONY: build clean

build:
	go build -o $(BINARY) .

clean:
	rm -f $(BINARY)
