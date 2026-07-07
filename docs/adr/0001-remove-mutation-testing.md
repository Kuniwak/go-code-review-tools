# 0001. mutation testing（gcrhmut）の除去

## ステータス

Accepted（2026-07-22）

## コンテキスト

`content-derived-names-for-payload` と `invariant-under-reorder` の 2 観点は、単一ファイルの AST 静的抽出では偽陽性が過大／生成パイプライン全体の検査になり抽出単位にならない、という理由で静的ルール（`hint/rule.go` の `Rules`）から外し、代わりに mutation testing（`gcrhmut`）で動的にカバーしていた。

`gcrhmut` はテストコード中の Go ソース文字列 fixture に意味を変えない変異（空行挿入・トップレベル宣言の並べ替え）を加えて `go test -overlay` で再実行し、失敗した mutant（kill）をレビューヒントとして出力する仕組みで、`fixmut`（発見・変異・検証・描画）/ `gotest`（go test seam）/ `mutation`（orchestrator）/ `tools/gcrhmut`（CLI）から成っていた。

しかしこの動的検査は実行が非常に遅く、`gcrhmut -range origin/master...HEAD` を手動実行する design-review の手順（`.ai/agents/design-review.md`）で毎回大きな時間コストを払っていた。得られる指摘は「fixture が期待値そのもの・位置がドメインそのものの場合は対象外」と裁定される割合も高く、遅さに見合う効果が乏しかった。

観点のテキスト定義だけを残しても、静的抽出も動的検査もなければレビューで機械的に効かせる手段がなく効果は薄い。

## 決定

mutation testing 一式を、それがカバーしていた 2 観点ごと除去する。

- **コード削除**: `mutation/`・`fixmut/`・`tools/gcrhmut/` を削除。`gotest/`（go test seam）は `gcrhmut` 専用で削除後に孤児化するため併せて削除。
- **ビルド設定**: `.goreleaser.yaml` の `gcrhmut` ビルド定義を削除（存在しない `main.go` を参照して release が失敗するのを防ぐ）。
- **観点削除**: `REVIEW_CRITERIA.md` の `rules` から `content-derived-names-for-payload` / `invariant-under-reorder` を削除（両者だけで構成されていた「A. 変更影響面の安定性」節ごと）。
- **孤児ユーティリティ削除**: `gitsrc.TouchedDirs` は `gcrhmut -range` 専用の public 関数だったため、除去後は本体とテストを削除（`every-element-justified`：参照元のない要素を残さない）。

一方で、meta_principle `semantic-role-separation`（意味と役割の分離）は **残す**。これは削除した 2 観点を `derives` に持っていたが、mutation testing とは独立に Phase D フォールバックの `review_question` レンズとして機能するため、宙に浮いた `derives` 参照と関連注記のみを掃除する。

## 影響

- design-review の手順から遅い動的検査が消え、`gcrhhint` による静的抽出と検査事項の目視レビューだけになる。
- リリースされる CLI は `gcrhdump` / `gcrhhint` / `gcrhdiff` の 3 つになる（`gcrhmut` は無くなる）。
- `content-derived-names-for-payload` / `invariant-under-reorder` の観点は自動検出されなくなる。位置・順序が成果物の意味部分へ伝播する不具合は、必要なら将来別の手段（静的解析ルールの追加など）で拾い直す余地を残す。
- mutation スタックはプロダクションコードから import されていない独立ツリーだったため、削除後も `go build ./...` / `go test ./...` は緑のまま。
- 以後、この種の設計判断は本ディレクトリ（`docs/adr/`）に ADR として残す。
