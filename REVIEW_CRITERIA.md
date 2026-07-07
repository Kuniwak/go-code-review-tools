# REVIEW_CRITERIA

コードレビュー(特に静的検査・LLM レビュア)の感度を上げるための基準集。

レビュアは全体を漠然と眺めても問題に気づきにくく、注意を局所的な意味構造
(AST、字句、パッケージ構造、コールグラフ、データフロー)に向けることで
検出感度が上がる。そのため本書の規則は、すべて
**「注目する構造クラス + NG 判定述語」** の対として書かれている。

## 構成(3層の導出構造)

```
最上位原理 (cost-directed change)
  └─ meta_principles (7)   … 規則にない新種の問題を拾う網。review_question を持つ
       └─ rules            … 構造クラス別の照準器。静的に抽出可能
```

使い方:

1. 差分の各ハンクに対して `rules` の attend パターンを照合し、ヒットしたら NG 述語で判定する。
2. どの規則にもヒットしない差分には、7つの meta_principle の `review_question` を機械的に当てる。
3. 規則同士・原理同士が衝突する場合は「緊張関係とその解決」を参照する。

各規則の `instance_here` は、このリポジトリで実際にこの基準が適用された
実例(検証用)。他プロジェクトへ移植する際は `instance_here` を差し替える。

---

## 最上位原理

```yaml
top_principle:
  id: cost-directed-change
  statement: >
    「将来どんな編集が起きやすいか」は設計のパラメータである。変更影響を一律に
    最小化するのではなく、影響を「修正コストの安い消費者」に誘導する。
    長寿命・高コストの成果物(証明、スナップショット、マイグレーション、
    APIクライアント、キャッシュ)から参照される名前・構造は、意味を変えない編集
    (行の挿入、宣言順の入れ替え、リネーム、要素の追加削除)に対して不変でなければ
    ならない。逆に、更新が安い検証器(テストの期待値)は敏感側に倒してよい。
  review_question: >
    この識別子/構造を参照している最も寿命の長い消費者は何か。想定される編集の
    うちどれがその参照を壊すか。壊れるなら、その影響をより安い消費者へ
    付け替えられないか。
```

---

## meta_principles

```yaml
meta_principles:

  - id: semantic-role-separation
    statement: >
      エンティティには「意味(それが何であるか)」と「役割(どこで使われるか)」があり、
      名前空間を分けて束縛する。意味は内容から導かれ安定、役割は位置・用途から導かれ
      揮発的。両者を1つの名前に混ぜると、意味の消費者が役割の揮発性に巻き込まれる。
    review_question: >
      この名前は「何であるか」と「どこで使われるか」のどちらを符号化しているか。
      両方なら、分離したとき誰が救われるか。
    evidence_here: >
      pred_<hash>(意味)と guard_L<n>(役割)の分離。ComposeGuard/ComposePostConditions
      という役割名の重複2関数 → 意味名 Conjunction への統合。State(意味)と
      StateWithID(格納という役割)の分離。

  - id: inconsistency-unrepresentable
    statement: >
      同じ事実を2箇所で表現できる型構造は、いつか矛盾した値を持つ。矛盾は
      「検出して直す」のではなく「表現不可能にする」。
    review_question: >
      この構造体・この2フィールドに、互いに矛盾する値を代入したらコンパイルは
      通るか。通るなら、それを防ぐのは誰(規約か型か)か。
    derives: [no-fact-duplication, reference-by-id, no-stringly-typed-domain]
    evidence_here: >
      State.ID 削除(map キーと矛盾可能だった)、IREdge.Tau 削除(Event と矛盾
      可能だった)、Predicate 型(StateID と述語の取り違えが表現可能だった)。

  - id: one-decision-one-place
    statement: >
      テキストの重複(DRY)ではなく判断の重複を禁じる。「これは既定値か」「この構文は
      どう組むか」「この順で並べる」という決定が2箇所に書かれていれば、片方だけ
      変更されて非一貫になる経路が存在する。
    review_question: >
      この if 条件・この書式・この比較は、コードベース内で唯一の実装か。
      同じ問いに答える別の実装を grep で見つけられるか。
    derives: [single-normalizer, one-printer-per-production, semantic-sort-key]
    evidence_here: >
      IsTrue への判定集約(EndEdge だけ判定が違った)、WriteDefinition への構文集約
      (3箇所の Sprintf)、名前つき比較関数 CompareState。

  - id: artifact-as-pure-function
    statement: >
      成果物は意味入力の決定的関数であれ。偶然の実行状態(イテレーション順、
      メモリ配置、時刻、並行完了順)が1ビットでも出力に漏れると、diff・キャッシュ・
      再現・レビューのすべてが劣化する。
    review_question: >
      同じ入力で2回実行してバイト同一か。同一でないなら、どの非決定源が
      どの経路で漏れているか。
    derives: [canonicalize-before-sink, semantic-sort-key]
    evidence_here: SortedStates/SortedEvents の徹底、内容ハッシュ ID。

  - id: every-element-justified
    statement: >
      生成物の各要素は自らの存在理由(参照元・必要性)を静的に指せなければならない。
      「あっても害はない」は不採用──未使用要素は読み手の注意を消費し、
      本質的な部分の境界を曖昧にする。
    review_question: >
      この定義・import・prelude・節を消したら成果物は壊れるか。壊れないなら、
      なぜ出力しているのか。
    derives: [emit-only-reachable, classification-gates-generation]
    evidence_here: >
      UsedMap による使用述語のみの出力、HasVars ゲート、構造的成立時は注記1行のみ。

  - id: provenance-through-channels
    statement: >
      変換で情報を落とすと、その段より後では復元できない。意味に不要でも診断・
      追跡に必要な情報(ソース位置、原文、宣言型)は、意味チャネルではなく
      非意味チャネル(コメント、別名、メタデータ欄)で終端まで運搬する。
    review_question: >
      この成果物の要素から元ソースの行・原文まで、機械的に遡れるか。
      遡る経路は意味部分を汚染していないか。
    derives: [provenance-through-pipeline]
    note: every-element-justified と緊張関係にある(「緊張関係とその解決」参照)。
    evidence_here: >
      全ノードへの Line 追加と json:"line" 化、自然言語述語の原文コメント
      (* n > 0 *)、宣言型のコメント (* type: (n :: Nat) *)。

  - id: verifier-sensitivity
    statement: >
      検査の分解能は、起こりうる回帰の分解能以上でなければならない。差分無視
      オプション、部分フィールド検査、encode 片道テストは「回帰が隠れられる場所」を
      検査器の中に作る。
    review_question: >
      この検査をすり抜けられる壊れ方を1つ構成できるか(無視されるフィールド、
      比較されない部分、読み戻されない直列化)。
    derives: [exact-assert-diff-for-message, roundtrip-for-serializers]
    evidence_here: >
      cmp.Diff 判定→厳密等値、部分検査→IR 全体の期待値、irjson の round-trip テスト。
```

---

## 緊張関係とその解決

meta_principle 同士は独立ではない。衝突面での判断基準を定めておく。

```yaml
tensions:

  - between: [every-element-justified, provenance-through-channels]
    conflict: 「最小に出せ」と「情報を運べ」は矛盾する
    resolution: >
      チャネル分離。意味チャネル(定義・参照)は最小に保ち、非意味チャネル
      (コメント・別名)で provenance を運ぶ。別名 guard_L<n> が「非意味チャネル」に
      置かれているのはこの解決の実例。

  - between: [verifier-sensitivity, cost-directed-change]
    conflict: >
      テストは厳密等値で「どんな出力変化でも壊れる」ようにする一方、証明は行ずれで
      「壊れない」ように守る。感度と安定性が逆方向に見える
    resolution: >
      消費者の修正コストで決める。テストの期待値は更新が安いので敏感側に倒し、
      証明・マイグレーション等の高コスト成果物は安定側に倒す。
      両者は cost-directed-change の両面である。
```

---

## rules

```yaml
rules:
  # ── B. 表現の一意性(単一情報源)────────────────────────
  - id: no-fact-duplication
    principle: 同じ事実を2箇所に持たない(乖離可能な冗長表現の禁止)
    attend:
      structure: struct 定義と、コレクションへの格納式
      pattern: |
        (a) m[x.F] = x — マップのキーと値のフィールドが同内容
        (b) フィールド値が同じ struct の別フィールドから計算される(y.Derived = f(y.Base))
        (c) 同一エンティティが複数コンテナに値として複製される
    ng: 片方だけ更新すると矛盾する状態が型として表現可能
    ok: >
      正規形は1箇所。両方必要な運搬時は WithX ラッパ等の一時結合、
      導出値は関数で都度計算
    instance_here: State.ID 削除、IREdge.Tau 削除、シンボル文字列→ID参照

  - id: reference-by-id
    principle: エンティティ間の参照は生成した表記文字列でなく ID で行う
    attend:
      structure: IR・モデル struct のフィールド型
      pattern: >
        他エンティティを指すフィールドが、表示用に生成された文字列(Sprintf 産)を
        保持している
    ng: 同じ参照表記が複数箇所で再生成される/表記変更が全参照箇所に波及する
    ok: named な ID 型で参照し、表記は出力段で一箇所で導出する
    instance_here: IREdge.Guard/Post が IRPredicateID に

  - id: no-stringly-typed-domain
    principle: ドメイン値・列挙は素のプリミティブで持ち回らない
    attend:
      structure: パッケージ境界を越えるシグネチャ、const 宣言、switch 文
      pattern: >
        意味論を持つ値(条件式、識別子、モード名、種別)が string/int のまま
        複数ファイル・複数パッケージに現れる。型なし文字列定数群が switch で分岐される
    ng: 別ドメインの値を取り違えても型検査を通る
    ok: named type + 型名を接頭辞に持つ定数群
    instance_here: Predicate 型、target.Name 型

  - id: single-normalizer
    principle: 既定値・中立元・正規形の判定は、値ごとにちょうど1つの関数に集約する
    attend:
      structure: リテラル比較式の出現分布
      pattern: >
        同じドメイン値に対する `x == <既定リテラル>`(""、0、nil、"true" 等)や
        正規化ロジックが2箇所以上に出現する。または構文位置ごとに判定条件が微妙に異なる
    ng: 判定基準の非一貫(片方だけ "" を見て "true" を見ない等)が可能な構造
    ok: IsDefault/IsZero/Normalize 相当の関数1つを全箇所が経由する
    instance_here: IsTrue への集約(EndEdge だけ != "" だった非一貫の是正)

  # ── C. 決定性 ─────────────────────────────────────
  - id: canonicalize-before-sink
    principle: 非決定的な列挙は、出力に到達する前に必ず正準化を通す
    attend:
      structure: データフロー(source→sink)
      pattern: >
        source = 順序不定の列挙(Go の map range、set、ディレクトリ走査、並行完了順)、
        sink = 直列化・書き出し・出力用 slice への append。両者を結ぶ経路上に
        ソート/正準化呼び出しがない
    ng: 実行ごとに成果物のバイト列が変わりうる経路の存在
    ok: Sorted*/Canonical* 関数を唯一の通り道にする(裸の range を sink 側に書かせない)
    instance_here: SortedStates 経由の徹底

  - id: semantic-sort-key
    principle: 正準順序はドメインとして意味のあるキーで定義する(手近なキーで代用しない)
    attend:
      structure: 比較関数(comparator)の本体
      pattern: >
        ソートキーが偶然の符号化(ID の辞書順、ハッシュ値順、ポインタ順)で、
        より意味のあるキー(ソース上の宣言順など)が構造体に存在する
    ng: 意味的に無関係なキーが人間の読む出力の順序を決める
    ok: 意味キーで比較。比較関数は名前つきで共有(インラインクロージャの重複禁止)
    corollary: >
      意味キーには一意性の保証が要る。キー衝突時に要素が消える実装
      (map 経由のソート)は NG
    instance_here: ID 辞書順→Line 順(CompareState)

  # ── D. 生成物の衛生 ────────────────────────────────
  - id: emit-only-reachable
    principle: 成果物には、成果物内から参照されるものだけを含める
    attend:
      structure: emitter のループとゲート条件
      pattern: >
        エンティティ集合の全件ループ出力(使用集合によるフィルタなし)。
        prelude・import・ヘルパ定義の無条件出力
    ng: 生成された成果物内に参照数 0 の定義・型・import が存在しうる
    ok: 消費者関係から used-set を計算してフィルタ。オプショナルな節は使用有無でゲート
    instance_here: UsedMap/OnlyPredicateWithUsedID、HasVars ゲート

  - id: classification-gates-generation
    principle: 事前判定で目的が既に達成されているなら、高コストな成果物は丸ごと省略する
    attend:
      structure: emitter 内の分類フラグの use-def
      pattern: >
        早期に計算された分類結果(「既に成立」「該当なし」等)が、出力を注記するだけで
        ゲートしていない(コメントに書くだけ、フラグを埋めるだけ)
    ng: 不要と判明している本体(義務・スキーマ・コード)が出力される
    ok: 分類が出力全体の形を決める(成立時は注記1行、本体は else 側)
    instance_here: Structurally=true なら定理も datatype も出さない

  - id: one-printer-per-production
    principle: 対象言語の1構文は、コード中のちょうど1箇所で組み立てる
    attend:
      structure: 字句(フォーマット文字列・リテラルの分布)
      pattern: >
        対象言語のキーワード・構文骨格(`definition`、`CREATE TABLE`、`func ` 等)が
        同一パッケージ内の複数のリテラルに出現する
    ng: 同じ構文の組み立てが分散し、書式変更が N 箇所に波及する
    ok: 構文ごとに Write<Production> 関数1つ、可変部は callback/引数で注入
    instance_here: WriteDefinition/WriteDatatype への集約(旧: definition が3箇所)

  - id: canonical-lexical-form
    principle: 生成テキストは対象言語の正準字句形に従う(見た目が同じだけの文字を混ぜない)
    attend:
      structure: emitter パッケージ内の文字列リテラル
      pattern: >
        出力に流れるリテラルに、対象言語がエスケープ表記を持つ文字の生形
        (Unicode 数学記号、スマートクォート、全角記号)が含まれる
    ng: 生 Unicode と正準エスケープの混在
    ok: >
      対象言語の正準表記に統一。ただし自ドメイン内部の文字列(検出器のスコープ外)には
      適用しない
    instance_here: ∧→\<and>(csdf 側の図言語の ∧ は対象外)

  - id: provenance-through-pipeline
    principle: 変換パイプラインの全段が、ソース位置情報を運搬し直列化まで保存する
    attend:
      structure: 各段の中間表現 struct 定義と直列化タグ
      pattern: >
        位置フィールド(Line/Span/Loc)を持たないノード種、または直列化時に落とすタグ
        (json:"-" 相当)
    ng: ある段以降でエラー・診断・別名を元ソースに対応付けられなくなる
    ok: >
      全ノード種に位置を持たせ、wire format にも含める。位置の用途は非意味部分
      (A群の規則)に限る
    instance_here: EndEdge/IRState/IRInit への Line 追加、json:"-"→"line"

  # ── E. API 契約の命名符号化 ─────────────────────────
  - id: name-encodes-contract
    principle: >
      関数名の接頭辞/接尾辞ファミリは入出力形状とエラー規約を符号化し、
      シグネチャと一致させる
    attend:
      structure: 公開関数の名前とシグネチャの対応表
      pattern: >
        ファミリ規約(例: Write*(w,X)=構造→出力 / Compile*=ソース→出力の全経路 /
        Must*=エラー時 panic / *String=文字列版 / Parse vs ParseBytes=入力型の区別)から
        逸脱する名前、または同ファミリ内での重複配管
    ng: 名前が示す契約とシグネチャ・挙動が食い違う(Compile の名で変換だけを行う等)
    ok: ファミリ表を1つ決め、全パッケージで同型に揃える
    instance_here: Compile→WriteLivelockFree 改名、MustParse の本体 API 昇格

  # ── F. テスト規律 ────────────────────────────────
  - id: exact-assert-diff-for-message
    principle: テストの合否は厳密等値が決め、差分ツールは失敗メッセージ専用にする
    attend:
      structure: テスト内の判定式
      pattern: >
        差分ライブラリの結果(オプションで差異を無視しうる)が if 条件になっている。
        期待値が構造体の一部フィールドのみ
    ng: 無視オプションや部分検査が回帰をすり抜けさせる構造
    ok: >
      want != got / DeepEqual が判定、diff は t.Error の中身。
      期待値は成果物・構造体の全体
    instance_here: cmp.Diff 判定→厳密等値+全 IR 期待値へ

  - id: roundtrip-for-serializers
    principle: 直列化器には decode∘encode = id の往復テストを必ず併設する
    attend:
      structure: パッケージ構造(encoder を含むパッケージのテストファイル)
      pattern: >
        Marshal/Encode を持つパッケージに、Unmarshal→厳密比較のテストが存在しない
    ng: 書き出せるが読み戻すと欠落・型崩れする wire format
    ok: encode→decode→元と厳密比較のテスト1本
    instance_here: irjson の TestCompileRoundTrips

  - id: must-helpers-shared
    principle: テスト配管のヘルパは重複させず本体 API に昇格して共有する
    attend:
      structure: テストファイル内のヘルパ関数の分布
      pattern: >
        小文字 mustXxx(t, ...) 型のヘルパ(parse+build 等の配管)が
        複数のテストパッケージに重複して存在する
    ng: 各テストパッケージが同じ配管を再実装する
    ok: 本体 API に MustParse / MustCompile*String 等を昇格して共有
    instance_here: csdf.MustParse への昇格

  - id: test-need-is-real-need
    principle: >
      テストで必要だった操作は利用者のテストでも必要になる。
      _test.go は外部から import できないため、テスト専用の private ヘルパは
      利用者側での配管重複＝本体 API 不足の兆候
    attend:
      structure: テストファイル内の未 export トップレベル関数
      pattern: >
        製品 API を包む配管(例: Parse(io.Reader) に対する parse(path string)。
        error を t.Fatal に変換するだけの薄いアダプタも含む)が
        テストファイル内の private 関数として定義されている
    ng: >
      テストだけが使う配管を private に留め、パッケージの利用者に同じ配管を
      再実装させる(「薄い・製品ロジックを含まない」は反論にならない。
      重複するのはロジックではなく配管そのもの)
    ok: >
      本体 API に MustParseFile(path string) Foo 等の公開ユーティリティを
      昇格して共有(panic 方式にすれば testing に依存しない)
    instance_here: parse(path) の MustParseFile(path) への昇格
```
