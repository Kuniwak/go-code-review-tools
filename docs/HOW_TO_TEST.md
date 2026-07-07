# テスト方法
## テストの実行方法
```console
$ go test ./...
```

## バイナリを使う方法
多くの場合は `go run ./tools/<id>/main.go` で十分です。
ビルドされたバイナリが必要な場合は Goreleaser を使って `./bin` 配下にビルドしてから利用してください。

```console
$ goreleaser build --clean --snapshot --single-target --id <id> -o ./bin
$ ls ./bin
<id>
```
