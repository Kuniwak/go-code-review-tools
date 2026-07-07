リリース方法
==========

```console
$ git checkout master
$ git pull origin master

$ actionlint && ghalint run
$ go test ./...

$ git tag x.x.x
$ git push --tags
```