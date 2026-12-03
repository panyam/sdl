
all: clean test

parser.go: ./grammar.y ./lexer.go imports.go utils.go chainexpr.go
	go run golang.org/x/tools/cmd/goyacc@v0.53.0 -o parser.go -p "SDL" grammar.y

clean: 
	rm -f parser.go

test: parser.go
	go test

# build: goyacc -o parser.go -p "SDL" grammar.y
