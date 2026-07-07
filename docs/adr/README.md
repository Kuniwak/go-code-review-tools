# Architecture Decision Records (ADR)

このディレクトリには、アーキテクチャや設計に関する意思決定の記録（ADR）を残す。
「なぜその変更をしたのか」を後から追えるようにするためのもの。

## 記法

- ファイル名は `NNNN-kebab-case-title.md`（4 桁連番 + 短いタイトル）。
- 各 ADR は次の節を持つ: **ステータス** / **コンテキスト** / **決定** / **影響**。
- ステータスは `Proposed`（提案中）/ `Accepted`（採用）/ `Superseded by NNNN`（別 ADR で置き換え）のいずれか。
- 一度 `Accepted` にした ADR は書き換えず、方針が変わったら新しい ADR を追加して古い方を `Superseded` にする（決定の履歴を残すため）。

## 一覧

- [0001](0001-remove-mutation-testing.md) — mutation testing（gcrhmut）の除去
