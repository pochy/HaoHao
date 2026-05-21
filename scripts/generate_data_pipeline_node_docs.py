#!/usr/bin/env python3
"""Generate docs/data-pipeline/*.md — one reference page per data pipeline step type."""

from __future__ import annotations

import json
import re
import sys
import ast
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[1]
CATALOG_PATH = REPO_ROOT / "backend/internal/service/data_pipeline_step_catalog.go"
FLOW_BUILDER_PATH = REPO_ROOT / "frontend/src/components/DataPipelineFlowBuilder.vue"
I18N_PATH = REPO_ROOT / "frontend/src/i18n/messages.ts"
OUTPUT_DIR = REPO_ROOT / "docs/data-pipeline"

CATEGORY_LABELS = {
    "input_output": "入力 / 出力",
    "extraction": "抽出",
    "transform": "変換",
    "quality": "品質",
    "schema": "スキーマ",
}

EXECUTION_PATHS = {
    "input_output": "API プレビュー / 本番 Run ともに、入出力境界として ClickHouse ワークテーブルと連携します。",
    "extraction": "非構造化処理（OCR・LLM・ファイル解析）を伴うステップは Preview 負荷が高く、Draft Run Preview の対象になりやすいです。",
    "transform": "主にパイプライン実行エンジン（コンパイル済み SQL / 行変換）で処理され、ClickHouse 上の中間結果として materialize されます。",
    "quality": "行単位の注釈・分岐・検証を行い、下流の output や quarantine 分岐の前提データを作ります。",
    "schema": "列名・型・マッピングのメタデータを整え、下流の BI 連携や API 出力の契約を固定します。",
}

SPECIAL_DOC_LINKS: dict[str, list[tuple[str, str]]] = {
    "input": [("Input のファイル種別", "../data-pipeline-input-file-types.md")],
    "extract_text": [("Draft Run Preview", "../data-pipeline-draft-run-preview.md")],
    "llm_extract_fields": [("LLM ノード設計", "../data-pipeline-llm-node.md")],
}

CROSS_DOC_LINKS = [
    ("Data Pipeline 利用者マニュアル", "../data-pipeline-manual.md"),
    ("UI と実装の概要", "../data-pipeline-ui-and-implementation.md"),
    ("非構造化処理の背景", "../data-pipeline-unstructured-processing.md"),
    ("Data Pipeline 概要", "../data-pipeline.md"),
]


def parse_catalog() -> list[dict[str, Any]]:
    text = CATALOG_PATH.read_text(encoding="utf-8")
    pattern = re.compile(
        r'\{Type:\s*DataPipelineStep(\w+),\s*Category:\s*"([^"]+)",\s*Order:\s*(\d+)\}',
    )
    entries: list[dict[str, Any]] = []
    for m in pattern.finditer(text):
        const_name, category, order = m.groups()
        step_type = go_const_to_step_type(const_name)
        entries.append({"step_type": step_type, "category": category, "order": int(order)})
    entries.sort(key=lambda e: (e["order"], e["step_type"]))
    if len(entries) != 37:
        raise SystemExit(f"expected 37 catalog entries, found {len(entries)}")
    return entries


def go_const_to_step_type(const_suffix: str) -> str:
    mapping = {
        "DetectLanguage": "detect_language_encoding",
        "Relationship": "relationship_extraction",
        "SnapshotSCD2": "snapshot_scd2",
        "PartitionFilter": "partition_filter",
        "WatermarkFilter": "watermark_filter",
        "RouteByCondition": "route_by_condition",
        "SampleCompare": "sample_compare",
        "QualityReport": "quality_report",
        "SchemaMapping": "schema_mapping",
        "SchemaCompletion": "schema_completion",
        "SchemaInference": "schema_inference",
        "EntityResolution": "entity_resolution",
        "UnitConversion": "unit_conversion",
        "EnrichJoin": "enrich_join",
        "LLMExtractFields": "llm_extract_fields",
        "JSONExtract": "json_extract",
        "ExcelExtract": "excel_extract",
        "ExtractText": "extract_text",
        "ExtractFields": "extract_fields",
        "ExtractTable": "extract_table",
        "ClassifyDocument": "classify_document",
        "ProductExtraction": "product_extraction",
        "ConfidenceGate": "confidence_gate",
        "RedactPII": "redact_pii",
        "HumanReview": "human_review",
    }
    if const_suffix in mapping:
        return mapping[const_suffix]
    # PascalCase -> snake_case
    s = re.sub(r"(?<!^)(?=[A-Z])", "_", const_suffix).lower()
    return s


def parse_i18n_map(map_name: str) -> dict[str, str]:
    text = I18N_PATH.read_text(encoding="utf-8")
    pattern = re.compile(rf"\n\s+{re.escape(map_name)}:\s*\{{(?P<body>.*?)\n\s+\}},", re.S)
    matches = list(pattern.finditer(text))
    if not matches:
        raise SystemExit(f"could not find Japanese dataPipelines.{map_name} in messages.ts")
    # messages.ts contains English first and Japanese later. The last matching block is the Japanese locale.
    m = matches[-1]
    names: dict[str, str] = {}
    for item in re.finditer(r"\s+([a-z_]+):\s*'((?:\\'|[^'])*)',?\s*$", m.group("body"), re.M):
        names[item.group(1)] = item.group(2).replace("\\'", "'")
    return names


def parse_default_config_literal(obj_src: str) -> dict[str, Any]:
    """Parse the simple JS object literals used by defaultConfig()."""
    obj_src = obj_src.replace("t('dataPipelines.defaultOutputDisplayName')", "'既定の出力テーブル'")
    obj_src = re.sub(r",\s*([}\]])", r"\1", obj_src)
    obj_src = re.sub(r"([{,]\s*)([A-Za-z_][A-Za-z0-9_]*)\s*:", r'\1"\2":', obj_src)
    obj_src = re.sub(r"\btrue\b", "True", obj_src)
    obj_src = re.sub(r"\bfalse\b", "False", obj_src)
    obj_src = re.sub(r"\bnull\b", "None", obj_src)
    parsed = ast.literal_eval(obj_src)
    if not isinstance(parsed, dict):
        raise ValueError("default config is not an object")
    return parsed


def parse_default_configs() -> dict[str, dict[str, Any]]:
    text = FLOW_BUILDER_PATH.read_text(encoding="utf-8")
    m = re.search(r"function defaultConfig\(type: DataPipelineStepType\).*?switch \(type\) \{(.*?)\n  default:", text, re.S)
    if not m:
        raise SystemExit("defaultConfig switch not found in DataPipelineFlowBuilder.vue")
    body = m.group(1)
    configs: dict[str, dict[str, Any]] = {}
    case_re = re.compile(r"case '([^']+)':\s*return (\{[\s\S]*?\})(?=\s*case |\s*default:|$)", re.M)
    for case_m in case_re.finditer(body):
        step_type = case_m.group(1)
        obj_src = case_m.group(2)
        try:
            configs[step_type] = parse_default_config_literal(obj_src)
        except (ValueError, SyntaxError):
            configs[step_type] = {"_raw": obj_src}
    for key, value in FALLBACK_CONFIGS.items():
        if key not in configs or "_raw" in configs.get(key, {}):
            configs[key] = value
    return configs


def upstream_spec(step_type: str) -> tuple[str, int | None, int | None]:
    if step_type == "input":
        return "上流エッジなし（グラフの起点）", 0, 0
    if step_type == "union":
        return "上流エッジ 2 本以上（複数分岐の縦結合）", 2, None
    if step_type == "join":
        return "上流エッジちょうど 2 本（左ストリーム・右ストリーム）", 2, 2
    if step_type == "enrich_join":
        return "上流エッジ 1 本（右側は config の dataset 参照）", 1, 1
    return "上流エッジ 1 本", 1, 1


def slug_for(step_type: str) -> str:
    return f"{step_type}.md"


def related_doc_links(step_type: str) -> str:
    lines = []
    for title, href in SPECIAL_DOC_LINKS.get(step_type, []):
        lines.append(f"- [{title}]({href})")
    for title, href in CROSS_DOC_LINKS:
        lines.append(f"- [{title}]({href})")
    return "\n".join(lines)


def config_table(config: dict[str, Any]) -> str:
    if not config:
        return "| キー | 説明 |\n| --- | --- |\n| （なし） | UI 既定では空オブジェクト。必要に応じて実行時メタデータのみ付与されます。 |\n"
    rows = ["| キー | 型の目安 | 説明 |", "| --- | --- | --- |"]
    for key, value in config.items():
        if key == "_raw":
            continue
        type_hint = type(value).__name__
        if isinstance(value, list):
            type_hint = "array"
        elif isinstance(value, dict):
            type_hint = "object"
        desc = CONFIG_KEY_HINTS.get(key, "Flow Builder の `defaultConfig` における既定フィールドです。")
        rows.append(f"| `{key}` | {type_hint} | {desc} |")
    return "\n".join(rows) + "\n"



FALLBACK_CONFIGS: dict[str, dict[str, Any]] = {
    "profile": {},
    "output": {
        "displayName": "既定の出力テーブル",
        "writeMode": "replace",
        "engine": "MergeTree",
        "orderBy": [],
        "columns": [],
    },
}

CONFIG_KEY_HINTS: dict[str, str] = {
    "sourceKind": "入力元の種別（`dataset` または work table 系）。",
    "datasetPublicId": "読み込むデータセットの public ID。",
    "chunkMode": "OCR テキストのチャンク単位（例: `page`）。",
    "textColumn": "LLM や言語検出の対象テキスト列。",
    "fields": "抽出・検証・マッピング対象のフィールド定義配列。",
    "rules": "変換・検証・クレンジング等のルール配列。",
    "joinType": "SQL 的な結合種別（`left` など）。",
    "leftKeys": "左ストリーム側の結合キー列。",
    "rightKeys": "右ストリーム側の結合キー列。",
    "threshold": "信頼度やスコアのしきい値。",
    "writeMode": "出力テーブルへの書き込みモード（例: `replace`）。",
    "engine": "ClickHouse テーブルエンジン（例: `MergeTree`）。",
}

CONFIG_KEY_HINTS.update(
    {
        "workTablePublicId": "読み込む managed Work table の public ID。`sourceKind=work_table` のときに使います。",
        "inputMode": "Drive file 入力を spreadsheet / json として展開するかを指定します。",
        "format": "Drive file 入力の形式指定。`inputMode` と同じ意味で扱われる場合があります。",
        "filePublicIds": "直接選択した Drive file の public ID 配列。",
        "sourceFileColumn": "Excel や商品抽出で参照する Drive file ID が入っている列。",
        "sourceColumn": "JSON・変換・出力などで参照する元列。",
        "recordPath": "JSON 入力内で 1 レコードとして展開する JSONPath。",
        "includeSourceColumns": "上流列を出力に残すかどうか。",
        "includeSourceMetadataColumns": "file_public_id などのメタデータ列を出力に残すかどうか。",
        "includeRawRecord": "展開前の JSON レコードを `raw_record_json` として保持するかどうか。",
        "maxRows": "Preview / Run で処理する最大行数の上限。重い抽出処理の安全弁です。",
        "sheetIndex": "Excel の対象シート番号（0 始まり）。",
        "sheetName": "Excel の対象シート名。指定時は index より意図が読みやすくなります。",
        "headerRow": "Excel / table 抽出でヘッダーとして扱う行番号、またはヘッダー有無。",
        "columns": "対象列、出力列、または union/output の列定義配列。ノード種別で意味が少し変わります。",
        "classes": "文書分類の候補ラベル、キーワード、優先度の配列。",
        "keywords": "分類や抽出で検索する語句の配列。",
        "priority": "複数ルールに一致した場合の優先度。大きい値を先に扱います。",
        "outputColumn": "結果を書き込む列名。",
        "confidenceColumn": "分類・抽出などの信頼度を書き込む列名。",
        "provider": "抽出方式。`rules` など実装済みの処理方式を指定します。",
        "outputMode": "出力形式。列追加・JSON併用・隔離のみなど、ノード種別ごとに選択肢があります。",
        "patterns": "正規表現や関係抽出パターンの配列。",
        "name": "出力フィールド名、または列定義名。",
        "description": "LLM や UI に渡すフィールド説明。抽出対象の意味を具体的に書きます。",
        "type": "期待する型（string / number / date など）。",
        "required": "必須フィールドとして扱うかどうか。",
        "enumValues": "許可する値の候補。LLM 抽出の検証にも使います。",
        "contextColumns": "LLM 抽出時に本文以外の文脈として渡す列。",
        "outputPrefix": "抽出結果の列名に付与する接頭辞。複数抽出結果の衝突を避けます。",
        "promptVersion": "LLM 抽出プロンプトのバージョン識別子。",
        "confidenceThreshold": "合格扱いにする信頼度の下限。",
        "maxInputChars": "LLM に渡す本文の最大文字数。コストと取りこぼしのバランスを決めます。",
        "source": "テーブル抽出の入力形式（区切り文字、OCR layout など）。",
        "delimiter": "区切り文字テキストを分割する文字。",
        "includeBoxes": "OCR の Bounding box JSON を含めるかどうか。",
        "sourceLabelColumn": "union 後に、どの上流分岐から来た行かを書き込む列名。",
        "joinStrictness": "ClickHouse JOIN の strictness。重複キー時の行増加挙動に影響します。",
        "rightSourceKind": "enrich_join の右側入力元種別。",
        "rightDatasetPublicId": "enrich_join で参照する右側データセットの public ID。",
        "rightWorkTablePublicId": "enrich_join で参照する右側 Work table の public ID。",
        "rightFields": "Drive file を右側ソースにする場合に展開するフィールド定義。",
        "rightInputMode": "右側 Drive file を spreadsheet / json として読むための形式指定。",
        "selectColumns": "join / enrich_join の後に残す列の指定。",
        "operation": "clean / normalize / transform などで実行する操作名。",
        "renames": "列名変更の source -> target 対応。",
        "sorts": "ソート条件の配列。",
        "aggregations": "集計定義の配列。",
        "conditions": "filter などで使う条件式配列。",
        "operator": "検証・条件分岐で使う比較演算子。",
        "value": "条件比較、補完、変換で使う固定値。",
        "statusColumn": "検証・ゲート・重複・レビューなどの状態を書き込む列。",
        "errorsColumn": "検証エラーの JSON を書き込む列。",
        "groupColumn": "重複グループ ID などのグループ識別列。",
        "mode": "行を残して注釈するか、条件に合う行だけを通すかなどの挙動。",
        "matchValues": "quarantine が対象にする status 値の配列。",
        "routeColumn": "条件分岐の結果ルートを書き込む列。",
        "defaultRoute": "どのルールにも一致しない場合のルート名。",
        "route": "filter mode で通す対象ルート名。",
        "dateColumn": "partition_filter の範囲判定に使う日付列。",
        "start": "範囲フィルターの開始値。",
        "end": "範囲フィルターの終了値。",
        "valueType": "比較値の型。datetime / number / string など。",
        "includeEnd": "終了値を範囲に含めるかどうか。",
        "partitionKey": "日付以外のパーティション列。",
        "partitionValue": "対象にするパーティション値。",
        "column": "主に処理対象となる列名。",
        "watermarkSource": "固定値か前回成功 Run の watermark を使うか。",
        "watermarkValue": "固定 watermark の値。",
        "inclusive": "watermark と同値の行を含めるかどうか。",
        "uniqueKeys": "SCD2 や output merge で 1 エンティティを識別するキー列。",
        "updatedAtColumn": "更新時刻または有効開始時刻として使う列。",
        "watchedColumns": "SCD2 で変更検知の対象にする列。空なら実装既定の比較になります。",
        "validFromColumn": "SCD2 の有効開始列名。",
        "validToColumn": "SCD2 の有効終了列名。",
        "isCurrentColumn": "SCD2 の現行行フラグ列名。",
        "changeHashColumn": "SCD2 の変更検知ハッシュ列名。",
        "dictionary": "entity_resolution の照合辞書。ID、名称、別名などを持たせます。",
        "valueColumn": "unit_conversion で換算対象となる数値列。",
        "unitColumn": "unit_conversion で元単位が入っている列。",
        "outputUnit": "換算後の標準単位。",
        "conversions": "元単位から標準単位への換算率定義。",
        "relationType": "relationship_extraction で出力する関係種別名。",
        "reasonColumns": "human_review の理由として参照する列配列。",
        "queueColumn": "レビューキュー名を書き込む列。",
        "queue": "レビューキューの既定名。",
        "createReviewItems": "レビューアイテムを実体として作成するかどうか。",
        "reviewItemLimit": "作成するレビューアイテムの最大件数。",
        "pairs": "sample_compare で比較する before / after 列ペア。",
        "field": "sample_compare で差分名として使うフィールド名。",
        "beforeColumn": "変更前の値を持つ列。",
        "afterColumn": "変更後の値を持つ列。",
        "displayName": "出力先 Work table の表示名。",
        "tableName": "出力先の物理または論理テーブル名。",
        "orderBy": "ClickHouse MergeTree の ORDER BY に使う列配列。",
        "scd2MergePolicy": "output の SCD2 merge 時に現行行や履歴をどう扱うか。",
        "deleteDetection": "差分入力から削除を検出したときの扱い。",
        "deleteMarkerColumn": "削除済みを表す列名。",
        "sameValidFromPolicy": "同一キー・同一 valid_from が来た場合の扱い。",
        "ingestedAtColumn": "取り込み時刻として使う列名。",
        "mappings": "schema_mapping の sourceColumn -> targetColumn 対応配列。",
        "domain": "schema_mapping 候補生成時の業務ドメイン名。",
        "schemaType": "schema_mapping 候補生成時のターゲットスキーマ種別。",
    }
)



SCENARIO_DB: dict[str, dict[str, str]] = {
    "invoice_ocr": {
        "title": "請求書受領トレイからの構造化",
        "scenario": "会計チームが毎朝アップロードされる PDF 請求書を、取引先マスタと突合しながら仕訳候補テーブルへ載せたい。",
        "dag": "input → extract_text → classify_document → llm_extract_fields → entity_resolution → validate → output",
        "bullets": "text 列の品質を先に確認し、document_type で請求書のみを通す。LLM フィールドは maxRows でコスト上限を設ける。",
        "output": "invoice_number, amount, vendor_normalized などが揃った行集合。低信頼行は gate_status で注釈。",
    },
    "crm_sync": {
        "title": "CRM エクスポートと社内マスタの突合",
        "scenario": "Salesforce から夜間に落ちる CSV を、社内の取引先コード体系に揃えてカスタマー 360 テーブルを更新したい。",
        "dag": "input → json_extract → clean → schema_mapping → enrich_join → deduplicate → output",
        "bullets": "json_extract でネスト列をフラット化。enrich_join の right は社内マスタ dataset。deduplicate は email + account_id。",
        "output": "顧客 1 行 1 レコードで、重複は duplicate_status に残る。",
    },
    "catalog_pim": {
        "title": "商品カタログ（PIM）の正規化",
        "scenario": "メーカーごとに異なる SKU 表記の Excel を、共通のカテゴリツリーと単位に揃えて EC 連携用に出力したい。",
        "dag": "input → excel_extract → product_extraction → unit_conversion → canonicalize → schema_mapping → output",
        "bullets": "excel_extract で headerRow を固定。unit_conversion で重量を kg に統一。canonicalize でブランド名揺れを吸収。",
        "output": "sku, title, category_path, weight_kg など EC 連携向け列。",
    },
    "incremental_etl": {
        "title": "増分 ETL（ウォーターマーク）",
        "scenario": "操作ログテーブルから updated_at が前回実行以降の行だけを取り込み、SCD2 履歴を維持したい。",
        "dag": "input → watermark_filter → transform → snapshot_scd2 → output",
        "bullets": "watermarkValue は前回 Run のメタデータと合わせる。snapshot_scd2 の uniqueKeys は業務キー id。",
        "output": "現行行 is_current=true と履歴行が分離されたスナップショット。",
    },
    "quality_loop": {
        "title": "品質ゲートと人手レビュー",
        "scenario": "OCR 抽出の信頼度がばらつく帳票を、自動通過・隔離・人手確認の 3 経路に振り分けたい。",
        "dag": "… → confidence_gate → route_by_condition → quarantine / human_review → output",
        "bullets": "confidence_gate は annotate で全行保持。route_by_condition で needs_review ルートを定義。",
        "output": "本番 output、quarantine 用 work table、レビューキュー列が揃ったデータ。",
    },
    "multi_source_union": {
        "title": "複数ソースの縦結合",
        "scenario": "国内・海外拠点それぞれの input から同じスキーマに近いデータを 1 つの学習用データセットにまとめたい。",
        "dag": "input (JP) ─┐\ninput (US) ─┼→ union → clean → output\ninput (EU) ─┘",
        "bullets": "union の sourceLabelColumn で由来ノードを保持。列欠損は schema_completion で補完。",
        "output": "source_node_id 付きの統合行。拠点別件数は quality_report で確認可能。",
    },
    "doc_rag": {
        "title": "社内規程の RAG 前処理",
        "scenario": "Drive 上の規程 PDF をテキスト化し、PII を落としてからチャンク単位でベクトル DB に載せたい。",
        "dag": "input → extract_text → detect_language_encoding → redact_pii → transform → output",
        "bullets": "chunkMode は page。redact_pii は email/phone を mask。transform で select_columns により必要列のみ。",
        "output": "normalized_text と file メタデータ付きの安全な行。",
    },
}

# Each step gets three scenario keys (node-specific emphasis in prose)
STEP_SCENARIOS: dict[str, tuple[str, str, str]] = {
    "input": ("invoice_ocr", "crm_sync", "catalog_pim"),
    "extract_text": ("invoice_ocr", "doc_rag", "quality_loop"),
    "json_extract": ("crm_sync", "catalog_pim", "incremental_etl"),
    "excel_extract": ("catalog_pim", "crm_sync", "invoice_ocr"),
    "classify_document": ("invoice_ocr", "quality_loop", "doc_rag"),
    "extract_fields": ("invoice_ocr", "doc_rag", "crm_sync"),
    "llm_extract_fields": ("invoice_ocr", "crm_sync", "quality_loop"),
    "extract_table": ("invoice_ocr", "catalog_pim", "crm_sync"),
    "product_extraction": ("catalog_pim", "invoice_ocr", "crm_sync"),
    "detect_language_encoding": ("doc_rag", "invoice_ocr", "quality_loop"),
    "profile": ("crm_sync", "catalog_pim", "incremental_etl"),
    "clean": ("crm_sync", "catalog_pim", "multi_source_union"),
    "canonicalize": ("catalog_pim", "crm_sync", "invoice_ocr"),
    "redact_pii": ("doc_rag", "crm_sync", "invoice_ocr"),
    "deduplicate": ("crm_sync", "multi_source_union", "incremental_etl"),
    "normalize": ("catalog_pim", "crm_sync", "invoice_ocr"),
    "validate": ("invoice_ocr", "crm_sync", "quality_loop"),
    "schema_mapping": ("catalog_pim", "crm_sync", "incremental_etl"),
    "schema_completion": ("multi_source_union", "crm_sync", "catalog_pim"),
    "schema_inference": ("catalog_pim", "crm_sync", "multi_source_union"),
    "union": ("multi_source_union", "crm_sync", "catalog_pim"),
    "join": ("crm_sync", "invoice_ocr", "catalog_pim"),
    "enrich_join": ("crm_sync", "catalog_pim", "invoice_ocr"),
    "entity_resolution": ("invoice_ocr", "crm_sync", "catalog_pim"),
    "unit_conversion": ("catalog_pim", "invoice_ocr", "incremental_etl"),
    "relationship_extraction": ("doc_rag", "crm_sync", "invoice_ocr"),
    "transform": ("incremental_etl", "doc_rag", "catalog_pim"),
    "partition_filter": ("incremental_etl", "crm_sync", "catalog_pim"),
    "watermark_filter": ("incremental_etl", "crm_sync", "invoice_ocr"),
    "snapshot_scd2": ("incremental_etl", "crm_sync", "catalog_pim"),
    "confidence_gate": ("quality_loop", "invoice_ocr", "catalog_pim"),
    "quarantine": ("quality_loop", "invoice_ocr", "crm_sync"),
    "human_review": ("quality_loop", "invoice_ocr", "crm_sync"),
    "route_by_condition": ("quality_loop", "crm_sync", "invoice_ocr"),
    "sample_compare": ("incremental_etl", "crm_sync", "catalog_pim"),
    "quality_report": ("quality_loop", "multi_source_union", "crm_sync"),
    "output": ("invoice_ocr", "incremental_etl", "multi_source_union"),
}

DEFAULT_RELATED: dict[str, list[str]] = {
    "input": ["extract_text", "json_extract", "profile", "output"],
    "extract_text": ["input", "detect_language_encoding", "extract_fields", "llm_extract_fields"],
    "output": ["validate", "schema_mapping", "transform"],
    "union": ["input", "clean", "schema_completion", "output"],
    "join": ["input", "transform", "validate", "output"],
    "llm_extract_fields": ["extract_text", "confidence_gate", "human_review", "validate"],
}

NODE_ROLE: dict[str, str] = {
    "input": "パイプライン全体の列スキーマとサンプル行の起点を定義する境界ノードです。Dataset、managed Work table、または Drive file 参照から読み込みます。",
    "output": "ClickHouse 上の managed Work table へ結果を書き込み、スケジュール Run の最終成果物とする境界ノードです。",
    "extract_text": "Drive 上のファイルを OCR し、下流が扱えるテキスト行へ変換するゲートウェイです。",
    "join": "同一 graph 内で分岐した左・右の 2 ストリームをキー列で結合し、1 つの行ストリームにまとめます。",
    "union": "2 本以上の上流分岐を列名ベースで縦結合（UNION ALL）し、1 つの行ストリームに統合します。",
    "enrich_join": "単一の上流ストリームに、別 Dataset / Work table を右側ソースとして結合して列を拡張します。",
    "profile": "行・列の状態を確認するための passthrough ノードで、データ内容は変更しません。",
    "validate": "検証ルールを graph に保存します。v1 の SQL 実行では passthrough ですが、品質メタデータの土台になります。",
}

NODE_DOC_GUIDES: dict[str, dict[str, Any]] = {
    "input": {
        "plain": "外部データをパイプラインの行ストリームへ変換する入口です。ここで選んだデータソースと列が、下流ノードの候補列、Preview、Graph validation の基準になります。",
        "input": "上流ノードはありません。Dataset、managed Work table、または Drive file の public ID を config で指定します。",
        "output": "Dataset / Work table では既存列をそのまま出します。Drive file では `file_public_id`, `file_name`, `mime_type`, `file_revision` を中心に、JSON / spreadsheet 展開列を追加できます。",
        "processing": ["sourceKind を見て dataset / work_table / drive_file のどれを読むか決める", "Drive file の場合は inputMode に応じてメタデータ行・JSON行・スプレッドシート行へ展開する", "下流の候補列と Preview sample の起点を作る"],
        "design": ["最初は最小列で Preview し、必要列が確定してから downstream を広げる", "Drive OCR へ進む場合はファイル単位の行を作り、構造化テーブルへ進む場合は業務キーを必ず含める", "複数 source を扱う場合は input を複数置き、union / join で明示的に合流する"],
        "pitfalls": ["sourceKind と publicId の組み合わせがずれると schema inference が失敗する", "Drive file 入力で inputMode を指定しないとファイルメタデータだけになり、JSON / Excel の中身は列化されない", "下流で列名を変える前に input 側の列名を変えると影響範囲が大きい"],
        "checklist": ["参照先 publicId が同一テナントで Preview 可能か", "下流で使う業務キー・更新時刻・本文列が含まれるか", "ファイル入力では file_public_id と file_name が残っているか"],
        "use_case_role": "最初の行集合と列契約を決める役割",
    },
    "extract_text": {
        "plain": "Drive ファイルを OCR して、下流が扱えるテキスト行に変換します。PDF や画像のままでは分類・抽出・検証ができないため、非構造化処理の最初の実処理になります。",
        "input": "`file_public_id` を含むファイル行。通常は input の Drive file 入力から受け取ります。",
        "output": "`ocr_run_public_id`, `page_number`, `text`, `confidence`, `layout_json`, `boxes_json` を出します。ページ単位の chunkMode では 1 ファイルが複数行になります。",
        "processing": ["Drive OCR サービスへ対象ファイルを渡す", "ページまたは指定 chunk 単位で text と confidence を materialize する", "レイアウト情報や bounding box を JSON として残し、後段の証跡確認に使える形にする"],
        "design": ["OCR 後すぐに detect_language_encoding や profile を置くと文字化けや空ページを発見しやすい", "LLM 抽出の前には classify_document で対象文書だけに絞るとコストが安定する", "boxes_json を残すとレビュー時に根拠位置を追いやすい"],
        "pitfalls": ["file_public_id がない上流に接続すると実行対象ファイルが分からない", "confidence が低いページをそのまま LLM に渡すと抽出結果も不安定になる", "大きな PDF を自動 Preview で繰り返すと待ち時間が長くなる"],
        "checklist": ["空の text 行が多すぎないか", "page_number と file_public_id で元ファイルへ戻れるか", "confidence が低いページを隔離する設計があるか"],
        "use_case_role": "ファイルをテキスト化し、後続の分類・抽出・レビューの素材を作る役割",
    },
    "json_extract": {
        "plain": "1 列に入っている JSON 文字列から必要な値を取り出し、通常の列として扱えるようにします。API レスポンス、Webhook payload、Drive JSON 入力の flatten に向きます。",
        "input": "`sourceColumn` に JSON 文字列または JSON record が入っている行。",
        "output": "設定した `fields[].column` を追加します。`includeSourceColumns=true` なら元の上流列も残り、`includeRawRecord=true` なら元 JSON も保持します。",
        "processing": ["sourceColumn の JSON を parse する", "recordPath で配列や nested object の対象レコードを選ぶ", "fields の JSONPath を列へ展開し、必要なら元列や raw JSON を残す"],
        "design": ["recordPath は sample JSON を見ながら先に確定する", "下流で schema_mapping するなら、この段階では元 API 名を残しておくと追跡しやすい", "maxRows を使って巨大配列の展開を制御する"],
        "pitfalls": ["recordPath が配列を指すと 1 入力行が複数出力行になり、後段の行数が増える", "sourceColumn が空文字や壊れた JSON の場合は抽出列が空になる", "JSONPath の typo は missing_upstream_columns では検出できないため Preview sample を見る必要がある"],
        "checklist": ["recordPath が意図した階層か", "抽出列の型が下流の validate と合っているか", "raw_record_json を保持する必要があるか"],
        "use_case_role": "ネストされた JSON payload を表形式の列へほどく役割",
    },
    "excel_extract": {
        "plain": "Drive 上の Excel / spreadsheet ファイルを読み取り、シート行をパイプラインの行として展開します。ファイル単位の入力を、業務データの行単位へ変換します。",
        "input": "`sourceFileColumn` に Drive file public ID が入っている行。",
        "output": "指定した sheet / header / columns に基づく表データ列を出します。設定により file_public_id, sheet_name, row_number などのメタデータも残します。",
        "processing": ["Drive file manifest からシート候補を確認する", "sheetIndex または sheetName と headerRow で読み取り範囲を決める", "列名を config の columns に合わせて行として materialize する"],
        "design": ["まず manifest で usedRange と headerRow を確認する", "メーカーや部署ごとにシート構造が違う場合は classify / route 後に別々の excel_extract を置く", "row_number を残すとエラー行を元 Excel へ戻しやすい"],
        "pitfalls": ["headerRow が 1 始まりか 0 始まりかを取り違えると列名がずれる", "複数シートの混在を単一設定で読むと欠損列が増える", "includeSourceColumns を落とすと元ファイルの文脈を追いにくい"],
        "checklist": ["対象シートが固定されているか", "ヘッダー行とデータ開始行が sample で正しいか", "元ファイルへ戻るメタデータ列を残しているか"],
        "use_case_role": "Excel ファイルをレコード行へ展開する役割",
    },
    "classify_document": {
        "plain": "文書やテキスト行にラベルを付け、後続処理を文書種別ごとに分けやすくします。抽出ルールや LLM prompt を切り替える前段に置くと効果があります。",
        "input": "`textColumn` または text 相当の列を持つ行。OCR 後の text を使うことが多いです。",
        "output": "`outputColumn`（例: document_type）、`confidenceColumn`、`document_type_reason` を追加します。",
        "processing": ["classes の keywords / pattern を上から評価する", "priority と一致度から文書ラベルを決める", "分類理由と信頼度を出し、route_by_condition や抽出ノードで使えるようにする"],
        "design": ["請求書、注文書、契約書など後段の抽出項目が違う単位で分類する", "分類直後に route_by_condition を置くと DAG が読みやすい", "曖昧な文書は confidence_gate / human_review に流す"],
        "pitfalls": ["keyword が広すぎると関係ない文書まで同じラベルになる", "priority を設定しないと複数一致時の意図が伝わりにくい", "分類ラベル名を下流条件に直書きすると変更時に壊れやすい"],
        "checklist": ["各 class に代表サンプルがあるか", "unknown / default の扱いを決めたか", "confidence の低い行をどう扱うか"],
        "use_case_role": "文書種別を決め、後続の抽出ルートを選ぶ役割",
    },
    "extract_fields": {
        "plain": "正規表現などのルールでテキストから決まったフィールドを抜き出します。フォーマットが比較的安定している帳票やログに向きます。",
        "input": "OCR text、メール本文、説明文などのテキスト列。",
        "output": "`fields[].name` の列に加えて `fields_json`, `evidence_json`, `field_confidence` を追加します。",
        "processing": ["fields ごとの patterns を text に適用する", "見つかった値を型に合わせて整形する", "根拠文字列や抽出位置を evidence_json に残す"],
        "design": ["日付、金額、ID など表記パターンが明確な項目からルール化する", "LLM 抽出と違い、規則が外れると取れないため validate と併用する", "evidence_json をレビュー画面や品質確認に残す"],
        "pitfalls": ["正規表現が greedy すぎると複数項目を巻き込む", "required=true の項目が取れない場合の扱いを決めないと output が不安定になる", "テキスト前処理なしで全角・半角・改行揺れを扱うと rule が増えすぎる"],
        "checklist": ["各 field に成功例と失敗例の sample があるか", "抽出値と evidence が一致しているか", "LLM に任せるべき曖昧項目を無理に regex 化していないか"],
        "use_case_role": "安定した書式からフィールド値と証跡を抽出する役割",
    },
    "llm_extract_fields": {
        "plain": "ローカル LLM でテキストから構造化フィールドを抽出し、証跡・型・enum・必須項目で採点します。ルール化しづらい文面の読み取りに使います。",
        "input": "`textColumn` と、任意の `contextColumns`。OCR 後の text と file_name を渡す構成が典型です。",
        "output": "各 field の値、`_confidence`, `_evidence_json`、全体の `fields_json`, `llm_status`, `llm_confidence`, `llm_reason`, `llm_warnings_json` を追加します。",
        "processing": ["maxInputChars で本文を切り、contextColumns と field 定義を prompt に渡す", "LLM の structured output を受け取る", "型・enum・required・evidence を検証し、自己申告ではない confidence を計算する"],
        "design": ["field description は帳票上の言い換えや例を含めて具体的に書く", "classify_document 後に置いて文書種別ごとに field 定義を分ける", "confidence_gate と human_review を後続に置き、低信頼行を人が見られるようにする"],
        "pitfalls": ["maxInputChars が小さいと後半ページの値が欠落する", "required を増やしすぎると llm_status が失敗寄りになりやすい", "enumValues が現場の表記揺れを含まないと正しい値も低信頼になる"],
        "checklist": ["field 名が output スキーマとして扱いやすい snake_case か", "description が人間にもモデルにも分かる具体性か", "maxRows と maxInputChars でコスト上限を決めているか"],
        "use_case_role": "曖昧な自然文から業務フィールドを証跡付きで取り出す役割",
    },
    "extract_table": {
        "plain": "テキスト内の繰り返し明細を、行番号付きの構造化テーブル行に変換します。請求書明細、CSV 風テキスト、OCR layout の表に向きます。",
        "input": "明細らしい text、または区切り文字を含む source text。",
        "output": "`table_id`, `row_number`, `row_json`, `source_text`, `table_column_count`, `table_missing_cell_count`, `table_confidence` を追加します。",
        "processing": ["source と delimiter / layout 設定に従って候補行を切り出す", "headerRow の有無を見て列数とセルを推定する", "各明細行を row_json と confidence 付きで出力する"],
        "design": ["表抽出後に json_extract / schema_mapping を置くと明細列を業務名へ整えやすい", "table_missing_cell_count が多い行は confidence_gate でレビューへ送る", "source_text を残すと表崩れの原因を確認しやすい"],
        "pitfalls": ["OCR が列位置を崩すと delimiter だけでは正しく分割できない", "headerRow の設定が違うと 1 行目がデータとして扱われる", "明細行が複数出るため親文書との join key を残す必要がある"],
        "checklist": ["親ファイル・ページへの参照列が残っているか", "列数と欠損セル数が期待範囲か", "明細の合計と帳票合計を後段で検証するか"],
        "use_case_role": "文書内の明細表を行データへ変換する役割",
    },
    "product_extraction": {
        "plain": "Drive の商品抽出結果を、商品単位のパイプライン行として展開します。カタログ、チラシ、EC 商品情報のレビューと連携するための抽出ノードです。",
        "input": "`sourceFileColumn` に Drive file public ID がある行。",
        "output": "商品名、ブランド、メーカー、型番、SKU、JAN、カテゴリ、価格 JSON、在庫 JSON、属性 JSON、信頼度、ステータスなどの `product_*` 列を出します。",
        "processing": ["Drive の商品抽出 item をファイル単位で取得する", "商品 item ごとに 1 行へ展開する", "証跡・属性・価格など可変構造は JSON として保持する"],
        "design": ["商品マスタへ入れる前に unit_conversion / canonicalize / schema_mapping を続ける", "maxItems で巨大カタログの展開上限を決める", "confidenceThreshold 未満は confidence_gate や human_review へ流す"],
        "pitfalls": ["includeSourceColumns=false にすると元ファイル文脈を失いやすい", "同じ商品が複数ページに出る場合は deduplicate が必要になる", "価格や属性は JSON のままなので下流で必要な項目を抽出する設計が必要"],
        "checklist": ["商品一意キー候補（SKU/JAN/型番）が取れているか", "product_confidence の低い行の扱いを決めたか", "属性 JSON をそのまま出すか列化するか"],
        "use_case_role": "商品候補を item 行として展開し、PIM 連携の素材を作る役割",
    },
    "detect_language_encoding": {
        "plain": "テキストの言語・encoding・文字化け傾向を判定し、正規化テキスト列を追加します。OCR や外部取り込み直後の品質確認に使います。",
        "input": "`textColumn` に自然文や OCR テキストが入っている行。",
        "output": "`language`, `encoding`, `normalized_text`, `mojibake_score`, `fixes_applied_json` を追加します。",
        "processing": ["textColumn の文字種と統計から language / encoding を推定する", "文字化け疑いを mojibake_score として計算する", "可能な補正を normalized_text と fixes_applied_json に残す"],
        "design": ["LLM や regex 抽出の前に置き、入力テキストの品質を上げる", "多言語データは route_by_condition で言語別処理へ分ける", "mojibake_score が高い行は quarantine / human_review に回す"],
        "pitfalls": ["短すぎる text は言語判定が不安定になる", "normalized_text を下流に使う場合は元 text も残して検証できるようにする", "encoding の推定結果だけでデータを落とすと必要行を失うことがある"],
        "checklist": ["textColumn に十分な文字量があるか", "normalized_text を下流の textColumn に使うか決めたか", "高 mojibake_score の扱いがあるか"],
        "use_case_role": "テキスト品質を見える化し、抽出前に補正する役割",
    },
    "profile": {
        "plain": "データを変更せず、現在の行・列の状態を確認するための軽量な観察ノードです。設計中にどこで行数や列が変わったかを見る目印にもなります。",
        "input": "任意の上流行ストリーム。",
        "output": "基本的に上流列をそのまま通します。実行メタデータや Preview で行数・列構成を確認します。",
        "processing": ["上流の列をそのまま受け取る", "Preview / run step metadata で row_count や sample を確認できる地点を作る", "下流へ同じ行ストリームを渡す"],
        "design": ["大きな変換の前後に置いて行数差を確認する", "schema_inference 前にサンプル列を見て対象列を絞る", "本番 graph では必要最小限にし、説明用のチェックポイントとして使う"],
        "pitfalls": ["profile 自体は品質を直さない", "行数差の原因を profile だけで特定することはできない", "大量に置きすぎると graph の意図が読みにくくなる"],
        "checklist": ["確認したい境界の直後に置いているか", "次に修正するノードが明確か", "不要になった profile を残しすぎていないか"],
        "use_case_role": "変換前後の状態を観察するチェックポイントの役割",
    },
    "clean": {
        "plain": "NULL 行の除外、欠損補完、制御文字除去など、分析や抽出の前に邪魔になる汚れを落とします。スキーマよりも行・値の衛生状態を整えるノードです。",
        "input": "任意の上流行ストリーム。rules[].columns に指定した列を参照します。",
        "output": "基本的に上流列を維持しますが、行の除外や値の置換により内容は変わります。",
        "processing": ["rules を順番に評価する", "drop_null_rows / fill_null / null_if / clamp / trim_control_chars / dedupe などを適用する", "下流へクレンジング済み行を渡す"],
        "design": ["OCR や外部 CSV の直後に置き、明らかな空行や制御文字を落とす", "業務ルールの検証は validate、機械的な清掃は clean と分ける", "行を落とす rule は Preview で件数差を必ず見る"],
        "pitfalls": ["drop 系 rule を早く置きすぎるとレビューすべき行まで消える", "fill_null の固定値が後段で本物の値と区別できなくなる", "dedupe は業務キーが曖昧だと必要行を落とす"],
        "checklist": ["各 rule の対象列が存在するか", "行を落とす rule の件数影響を確認したか", "annotate すべき品質問題を clean で消していないか"],
        "use_case_role": "入力データの明らかな汚れを取り除く役割",
    },
    "canonicalize": {
        "plain": "表記揺れを標準値へ寄せます。会社名、ブランド名、カテゴリ名、都道府県など、同じ意味なのに書き方が違う値を揃えます。",
        "input": "rules[].column に指定した文字列列。",
        "output": "rules[].outputColumn または元列名に標準化値を書き、`canonicalization_json` に処理内容を残します。",
        "processing": ["trim / lowercase / uppercase / normalize_spaces / remove_symbols / zenkaku_to_hankaku_basic などを適用する", "mappings で任意の値を標準値へ置換する", "変換履歴を canonicalization_json にまとめる"],
        "design": ["entity_resolution や join の前に置くとキー揺れを減らせる", "元列を残したい場合は outputColumn を別名にする", "辞書が増える場合はマスタ化し、graph 内の mappings を肥大化させすぎない"],
        "pitfalls": ["lowercase などの機械変換だけでは同義語は揃わない", "記号除去で SKU やコードの意味が変わる場合がある", "元列を上書きすると監査時に元値が追いにくい"],
        "checklist": ["標準化後の列名を下流が参照しているか", "元値を残す必要があるか", "mappings の更新責任者が決まっているか"],
        "use_case_role": "表記揺れを下流で扱いやすい標準値へ揃える役割",
    },
    "redact_pii": {
        "plain": "メール、電話番号、郵便番号、API key らしい値などを検出し、マスク済み列を作ります。RAG 前処理や外部共有前の安全化に使います。",
        "input": "`columns` に指定したテキスト列。",
        "output": "対象列 + `outputSuffix` のマスク済み列、`pii_detected`, `pii_types_json` を追加します。",
        "processing": ["指定列を PII pattern で走査する", "mode に応じて値を mask / remove する", "検出有無と種別を JSON として残す"],
        "design": ["元列を残すかどうかは用途で決める。RAG には redacted 列を使うのが安全", "PII 検出後に quality_report を置くと混入率を把握できる", "秘密情報らしい値も types に含める"],
        "pitfalls": ["正規表現ベースの検出は過検知・見逃しがある", "元列を output にそのまま出すとマスクの意味が薄れる", "住所や氏名など文脈依存 PII は別途レビューが必要"],
        "checklist": ["下流が redacted 列を参照しているか", "pii_detected=true の行を監視しているか", "元列を保存する必要とリスクを確認したか"],
        "use_case_role": "個人情報や秘密情報の露出を減らす役割",
    },
    "deduplicate": {
        "plain": "指定キーで重複レコードを見つけ、グループ ID、重複ステータス、生存フラグを付けます。必要に応じて先頭行だけを残すこともできます。",
        "input": "`keyColumns` に指定したキー列を持つ行。",
        "output": "`duplicate_group_id`, `duplicate_status`, `survivor_flag`, `match_reason` を追加します。mode により行を全保持または絞り込みます。",
        "processing": ["keyColumns の値を正規化して重複候補をグループ化する", "グループごとに survivor を決める", "annotate なら全行に注釈、keep_first なら代表行だけ通す"],
        "design": ["最初は annotate で影響を見てから keep_first に切り替える", "canonicalize 後に置くと表記揺れによる重複漏れを減らせる", "出力先が一意キー制約を期待する場合は output 前に置く"],
        "pitfalls": ["keyColumns が空だと実質的な重複判定にならない", "メールだけなど粒度が粗いキーは別人をまとめる恐れがある", "keep_first はどの行が残るかのルールを説明できる必要がある"],
        "checklist": ["業務上の一意キーとして妥当か", "survivor の決め方を運用者が理解しているか", "重複行を隔離・レビューする必要があるか"],
        "use_case_role": "同じ実体を表す複数行を検出し、代表行を決める役割",
    },
    "normalize": {
        "plain": "値の形式を揃えます。空白除去、大小文字、数値 parse、日付 format、丸め、スケール変換など、型や表記を機械的に整えるノードです。",
        "input": "rules[].column に指定した列。",
        "output": "基本的に上流列を維持し、対象列の値を標準形式へ更新します。",
        "processing": ["rules を順番に評価する", "operation ごとの形式変換を対象列へ適用する", "下流の validate / join / output が扱いやすい値にする"],
        "design": ["join key や validate 対象列の前処理として置く", "日付・数値は output の型に合わせて早めに揃える", "値の意味を変える変換は transform ではなく normalize として明示する"],
        "pitfalls": ["文字列としてのコードを数値化すると先頭ゼロが落ちる", "round / scale は金額や単位の意味を変える可能性がある", "map_values の辞書が古いと unknown が増える"],
        "checklist": ["変換前後のサンプルを確認したか", "コード列を誤って数値化していないか", "normalize 後の列を下流が参照しているか"],
        "use_case_role": "値の形式を安定させ、後続処理の前提を作る役割",
    },
    "validate": {
        "plain": "必須値、範囲、パターン、許可値などのビジネスルールで行を検査します。行をすぐ消すより、状態とエラーを列として残すことで運用しやすくします。",
        "input": "rules[].column に指定した検証対象列。",
        "output": "上流列に `validation_status` と `validation_errors_json` を追加します。",
        "processing": ["rules の条件を各行に適用する", "違反内容を validation_errors_json に集約する", "合否を validation_status として下流へ渡す"],
        "design": ["output 直前に置くと外部連携前の契約チェックになる", "抽出直後にも置くと低品質原因を早く見つけられる", "quarantine / route_by_condition と組み合わせて失敗行を分離する"],
        "pitfalls": ["validate だけでは行を物理的に分離しない", "必須チェックを多くしすぎると、初期導入時に全行 NG になりやすい", "型が揃っていない列を検証すると false negative が増える"],
        "checklist": ["検証失敗行の送付先があるか", "operator と value の型が合っているか", "validation_errors_json を運用者が読めるか"],
        "use_case_role": "出力前に業務ルール違反を見える化する役割",
    },
    "schema_mapping": {
        "plain": "入力列をターゲットスキーマの列名へ対応付けます。ソースごとに列名が違うデータを、共通の出力契約へ寄せるノードです。",
        "input": "`mappings[].sourceColumn` に指定した列。",
        "output": "`mappings[].targetColumn` を作ります。`includeSourceColumns=true` なら元列も残し、mapping の confidence / status / reason / json も追加します。",
        "processing": ["sourceColumn の値を targetColumn へコピーまたは変換する", "候補生成を使う場合は domain / schemaType をヒントにする", "mapping の状態と理由をメタ列として残す"],
        "design": ["出力先 API / BI / warehouse の契約列名をここで固定する", "複数 input を union する前に同じ target 名へ揃える", "元列を残す期間を決め、安定後に output columns で絞る"],
        "pitfalls": ["targetColumn が重複すると意図しない上書きになる", "includeSourceColumns=false にするとデバッグ時に元値が見えない", "候補生成を使っても最終確認は人が行う必要がある"],
        "checklist": ["ターゲットスキーマの正本があるか", "sourceColumn が Preview で実在するか", "不要な元列を output 前に落とすか"],
        "use_case_role": "入力ごとの列名を共通スキーマへ揃える役割",
    },
    "schema_completion": {
        "plain": "ターゲットスキーマに必要だが上流にない列を補完します。定数、フォールバック、式などで列を埋め、下流の出力契約を満たします。",
        "input": "任意の上流行。rules で targetColumn と補完方法を指定します。",
        "output": "上流列に rules[].targetColumn を追加します。",
        "processing": ["rules の targetColumn が既にあるか確認する", "不足または空値の場合に補完値を作る", "スキーマに必要な列を揃えて下流へ渡す"],
        "design": ["schema_mapping の後に置くと不足列をまとめて補える", "union 前に各分岐で補完するか、union 後にまとめて補完するかを選ぶ", "補完値が固定値なのか推定値なのか分かる列名・理由を残す"],
        "pitfalls": ["補完値が実データと見分けられないと監査しづらい", "targetColumn の typo は新しい不要列を作ってしまう", "全行に同じ値を入れると後段の品質レポートだけでは異常に見えにくい"],
        "checklist": ["補完対象が正本スキーマに存在するか", "補完値の根拠を説明できるか", "補完後に validate で契約を確認するか"],
        "use_case_role": "不足列を埋め、出力スキーマを完成させる役割",
    },
    "schema_inference": {
        "plain": "サンプル行から型候補、必須度、欠損、enum 候補などを推定し、スキーマ設計の材料を出します。未知データの初期調査に向きます。",
        "input": "任意の上流行。columns を空にすると広くサンプルします。",
        "output": "`schema_inference_json`, `schema_field_count`, `schema_confidence` を追加します。",
        "processing": ["sampleLimit の範囲で対象列をサンプリングする", "値の型、欠損率、代表値、enum 候補を推定する", "推定結果を JSON と confidence にまとめる"],
        "design": ["新しい source を扱う初回に profile とセットで使う", "推定結果を見て schema_mapping / validate の初期案を作る", "本番 graph では毎回必要か、設計時だけ使うかを決める"],
        "pitfalls": ["サンプルにない値は推定できない", "ID 文字列を数値と誤推定する場合がある", "schema_inference は契約を強制しないため validate が別途必要"],
        "checklist": ["sampleLimit がデータのばらつきを含むか", "推定型を人が確認したか", "推定結果から下流スキーマに反映したか"],
        "use_case_role": "未知データの列構造を調べ、設計案を作る役割",
    },
    "union": {
        "plain": "2 本以上の上流分岐を UNION ALL で縦に結合します。拠点別、ファイル種別別、取り込み経路別のデータを 1 つの行ストリームにまとめます。",
        "input": "同じ意味の列を持つ 2 本以上の上流分岐。列名が欠けていても NULL 補完されます。",
        "output": "全上流の列を統合した列集合と、任意の `sourceLabelColumn` を出します。",
        "processing": ["各 upstream の列集合を集める", "columns 指定があれば出力列を制御する", "足りない列は NULL とし、sourceLabelColumn に由来を入れる"],
        "design": ["union 前に schema_mapping で列名を揃えると後段が簡単になる", "sourceLabelColumn を残すと拠点別品質や異常調査がしやすい", "結合後すぐに clean / schema_completion / quality_report を置く"],
        "pitfalls": ["意味が違う同名列を union すると後段で区別できない", "列名が揃っていないと NULL が増え、品質が落ちたように見える", "join と違い横結合ではないため、同じ ID の行は統合されない"],
        "checklist": ["同名列の意味と型が一致しているか", "sourceLabelColumn を出すか", "union 後の行数が各 upstream の合計に近いか"],
        "use_case_role": "複数経路の行を縦に積み、一つの処理対象にまとめる役割",
    },
    "join": {
        "plain": "同じ graph 内の 2 本の上流ストリームをキーで横結合します。左ストリームを基準に、右ストリームの列を追加する用途が中心です。",
        "input": "左 upstream と右 upstream の 2 本。`leftKeys` と `rightKeys` がそれぞれの列に存在する必要があります。",
        "output": "left / right の列を join 結果として出します。selectColumns で出力列を絞れます。",
        "processing": ["incoming edge の 1 本目を左、2 本目を右として扱う", "leftKeys / rightKeys でキー照合する", "joinType と joinStrictness に従って結合結果を作る"],
        "design": ["右側のキーが一意かどうかを先に deduplicate / profile で確認する", "別 dataset を右側にしたいだけなら enrich_join の方が graph が単純になる", "結合後は行数増加と NULL 増加を quality_report で見る"],
        "pitfalls": ["右キーが重複していると行数が爆発する", "edge の左右が意図と違うと leftKeys/rightKeys の警告が出る", "selectColumns を設定しないと同名列の扱いが読みにくくなる"],
        "checklist": ["左右のキー列が Preview で存在するか", "右側キーが一意または許容重複か", "結合後の行数が想定範囲か"],
        "use_case_role": "2つの処理結果をキーで横に結合する役割",
    },
    "enrich_join": {
        "plain": "現在の上流ストリームに、別 Dataset / Work table / Drive 入力を右側ソースとして結合します。参照マスタで行を拡張するための join です。",
        "input": "上流 1 本と、config で指定する右側データソース。",
        "output": "上流列に右側ソースの列を結合した結果を出します。selectColumns で必要列だけにできます。",
        "processing": ["rightSourceKind と publicId から右側 schema を読む", "leftKeys / rightKeys で照合する", "joinType / joinStrictness に従って上流行へ列を付加する"],
        "design": ["取引先マスタ、商品マスタ、カテゴリ表など参照系データに向く", "右側マスタの publicId は環境ごとに変わりやすいので運用時に確認する", "結合できなかった行を validate / quality_report で検出する"],
        "pitfalls": ["右側 dataset の権限がないと Preview で schema を引けない", "rightKeys の型が左と違うと一致率が下がる", "右マスタが重複キーを持つと join と同じく行数が増える"],
        "checklist": ["右側 publicId が正しいか", "左右キーの正規化が済んでいるか", "未照合行の扱いを決めたか"],
        "use_case_role": "参照マスタの情報を現在の行へ付加する役割",
    },
    "entity_resolution": {
        "plain": "抽出値を辞書内のエンティティ候補へ名寄せします。取引先名、ブランド名、店舗名など、人間には同じだが表記が揺れる値を ID に寄せます。",
        "input": "`column` に指定した名称・ラベル列。",
        "output": "`<prefix>_entity_id`, `<prefix>_match_score`, `<prefix>_match_method`, `<prefix>_candidates_json` を追加します。",
        "processing": ["対象列を辞書 entries と exact / contains などで照合する", "候補ごとの score と method を作る", "最良候補を entity_id として出し、候補一覧を JSON に残す"],
        "design": ["canonicalize 後に置くと一致率が上がる", "match_score が低い行は human_review に回す", "辞書は小さく始め、誤マッチを見ながら育てる"],
        "pitfalls": ["同名企業や短い略称は誤マッチしやすい", "辞書が古いと新規取引先が未解決になる", "entity_id を確定値として扱う前に score 閾値を決める必要がある"],
        "checklist": ["辞書に代表表記と別名が入っているか", "低 score の扱いがあるか", "元の表記列を残しているか"],
        "use_case_role": "表記揺れのある名称を管理 ID に寄せる役割",
    },
    "unit_conversion": {
        "plain": "数値と単位を標準単位へ換算します。g/kg、mm/cm、税抜/税込風の固定換算など、比較や集計前に値の単位を揃えるために使います。",
        "input": "rules[].valueColumn と rules[].unitColumn。",
        "output": "`<valueColumn>_normalized`, `<valueColumn>_unit`, `conversion_context_json` を追加します。",
        "processing": ["unitColumn の値を conversions と照合する", "換算率を valueColumn に掛けて標準値を作る", "元単位・換算率・結果を conversion_context_json に残す"],
        "design": ["商品・在庫・計測値を join / aggregate する前に置く", "標準単位は output 契約に合わせて固定する", "単位が空の行は validate か human_review へ流す"],
        "pitfalls": ["単位表記の揺れを canonicalize しないと換算漏れが出る", "温度や通貨など単純倍率で済まないものは別設計が必要", "出力列名を明示しないと下流が元値と標準値を取り違える"],
        "checklist": ["全単位の換算率を確認したか", "換算できない単位の扱いがあるか", "標準単位の列名が明確か"],
        "use_case_role": "値を比較可能な標準単位へ揃える役割",
    },
    "relationship_extraction": {
        "plain": "文書内の source / target の関係を正規表現で抽出し、構造化 JSON と件数にします。契約書、規程、議事録などから関係候補を取り出す用途です。",
        "input": "`textColumn` に関係記述を含むテキスト。",
        "output": "`relationships_json`, `relationship_count` を追加します。",
        "processing": ["patterns[].pattern を textColumn に適用する", "capture group から source / target 相当の値を抽出する", "relationType ごとに relationships_json へ格納する"],
        "design": ["RAG 前処理で文書間リンクや用語関係を持たせる", "LLM 抽出より軽いが、パターンが明確な関係に絞る", "relationship_count が 0 の行を quality_report で監視する"],
        "pitfalls": ["自由文の言い換えが多い関係は regex だけでは拾いきれない", "capture group の設計が曖昧だと JSON が下流で使いづらい", "改行をまたぐ関係表現に注意が必要"],
        "checklist": ["relationType の命名が下流で使いやすいか", "source / target の根拠を確認できるか", "0件行の扱いを決めたか"],
        "use_case_role": "テキスト内の関係候補を構造化する役割",
    },
    "transform": {
        "plain": "列選択、列削除、列名変更、行フィルター、ソート、集計などの汎用変換を行います。専用ノードに当てはまらない表形式の整形を担当します。",
        "input": "任意の上流行。operation に応じて columns / renames / conditions / sorts / aggregations を参照します。",
        "output": "operation に応じた列集合を出します。select/drop/rename は列構成が変わり、filter/sort は主に行集合が変わります。",
        "processing": ["operation を選ぶ", "operation ごとの設定を上流列に適用する", "下流が期待する列・行順・集計粒度へ整える"],
        "design": ["単純な列整理は output 直前にまとめると読みやすい", "rename は schema_mapping と責務が重なるため、契約名への変換は schema_mapping に寄せる", "filter は行を落とすため Preview で件数差を見る"],
        "pitfalls": ["select_columns で必要列を落とすと下流の missing_upstream_columns が出る", "aggregate 後は粒度が変わるため join key が使えなくなる場合がある", "sort は最終出力の物理順を保証するものではない"],
        "checklist": ["operation 後の列一覧を確認したか", "行粒度が変わる操作か", "schema_mapping / clean / normalize で表現した方が明確ではないか"],
        "use_case_role": "表形式データを任意の形へ整える役割",
    },
    "partition_filter": {
        "plain": "日付範囲やパーティション値で行を絞ります。Backfill、月次処理、Preview 範囲制限など、処理窓を明示するためのフィルターです。",
        "input": "`dateColumn` または `partitionKey` を持つ行。",
        "output": "上流列を維持し、条件に合う行だけを通します。",
        "processing": ["dateColumn を valueType に従って比較する", "start / end / includeEnd で範囲を決める", "partitionKey / partitionValue があれば追加条件として絞る"],
        "design": ["重い OCR / LLM の前に置くとコストを抑えられる", "Backfill の範囲を graph に明示できる", "watermark_filter とは目的が違い、こちらは固定の処理窓に向く"],
        "pitfalls": ["timezone の扱いを曖昧にすると境界日の行がずれる", "includeEnd=false のまま月末を指定すると最終時点が落ちる場合がある", "dateColumn の型が文字列だと比較順に注意が必要"],
        "checklist": ["範囲境界のサンプル行を確認したか", "timezone / valueType を明示したか", "対象外行を隔離する必要があるか"],
        "use_case_role": "処理対象の期間・パーティションを絞る役割",
    },
    "watermark_filter": {
        "plain": "指定 watermark より新しい行だけを残します。増分 ETL で前回処理済みのデータを再処理しないためのフィルターです。",
        "input": "`column` に更新時刻・連番・文字列 watermark を持つ行。",
        "output": "上流列を維持し、watermark 条件を満たす行だけを通します。",
        "processing": ["watermarkSource が fixed なら watermarkValue を使う", "previous_success なら前回成功 Run の watermark を参照する", "inclusive に応じて `>` または `>=` 相当で比較する"],
        "design": ["updated_at や sequence_id のように単調増加に近い列を使う", "初回ロードと増分ロードで watermarkSource を切り替える運用を決める", "snapshot_scd2 の前に置くと履歴処理対象を減らせる"],
        "pitfalls": ["updated_at が遅延更新されるデータでは取りこぼしが起きる", "inclusive=true は重複処理を生む可能性がある", "固定 watermark を更新し忘れると毎回同じ範囲を処理する"],
        "checklist": ["watermark 列が null でないか", "前回成功 Run の基準が運用に合うか", "遅延到着データの許容方針があるか"],
        "use_case_role": "前回以降の増分行だけを通す役割",
    },
    "snapshot_scd2": {
        "plain": "一意キーと更新時刻から SCD Type 2 の履歴列を作ります。顧客属性や商品マスタなど、過去の状態を履歴として残したいデータに使います。",
        "input": "`uniqueKeys`, `updatedAtColumn`, 任意の watchedColumns を持つ行。",
        "output": "上流列に `valid_from`, `valid_to`, `is_current`, `change_hash` を追加します。",
        "processing": ["uniqueKeys ごとに行をグループ化する", "updatedAtColumn 順に並べ、watchedColumns の変化を検知する", "各バージョンの有効期間と現行フラグを計算する"],
        "design": ["watermark_filter の後に置き、増分対象だけで履歴を更新する", "output の writeMode=scd2_merge と合わせて運用する", "watchedColumns は履歴化したい属性に絞る"],
        "pitfalls": ["uniqueKeys が不完全だと別エンティティの履歴が混ざる", "updatedAtColumn が同一値の場合の順序が曖昧になる", "watchedColumns を空にした場合の比較対象を理解しておく必要がある"],
        "checklist": ["一意キーが本当に一意か", "同一時刻更新の扱いを決めたか", "output 側の SCD2 merge 設定と一致しているか"],
        "use_case_role": "変更履歴を有効期間付きの行へ変換する役割",
    },
    "confidence_gate": {
        "plain": "OCR や抽出の信頼度から gate status を付け、低信頼行をレビューや隔離へ回せるようにします。自動処理と人手確認の境界を作るノードです。",
        "input": "confidence や score 系の列。scoreColumns を指定する場合は複数列から判定します。",
        "output": "`gate_score`, `gate_status`, `gate_reason` を追加します。mode により全行保持または pass 行のみ通過します。",
        "processing": ["対象 score を読み取る", "threshold と比較して pass / needs_review などの状態を決める", "理由を gate_reason に残す"],
        "design": ["初期は annotate で全行を残し、品質を見てから filter_pass を検討する", "llm_extract_fields や product_extraction の直後に置く", "route_by_condition / human_review / quarantine と組み合わせる"],
        "pitfalls": ["threshold を高くしすぎるとレビュー量が増えすぎる", "低すぎると誤抽出が自動通過する", "複数スコアのどれを見るかを明確にしないと運用者が判断できない"],
        "checklist": ["threshold の根拠が sample で確認されているか", "needs_review 行の後続ルートがあるか", "gate_reason がレビュー担当に伝わるか"],
        "use_case_role": "自動通過と人手確認の境界を作る役割",
    },
    "quarantine": {
        "plain": "低品質、低信頼、検証失敗などの行を通常出力から分離します。データを捨てるのではなく、別 output やレビュー用 work table に逃がす考え方です。",
        "input": "`statusColumn` に状態値を持つ行。",
        "output": "基本的に上流列を維持します。outputMode により隔離対象だけ、通過行だけ、または用途に応じた行を通します。",
        "processing": ["statusColumn の値を matchValues と比較する", "outputMode に従って quarantine_only / pass_only などを選ぶ", "下流 output へ隔離対象または通過対象を渡す"],
        "design": ["validate / confidence_gate の後に置く", "本番 output と quarantine output を分けると運用しやすい", "隔離理由列を必ず残す"],
        "pitfalls": ["matchValues が空だと想定どおり隔離されない", "通常 output 側と隔離 output 側の DAG が混ざると結果が読みにくい", "隔離行を再処理する導線がないと溜まるだけになる"],
        "checklist": ["statusColumn が存在するか", "matchValues が実際の status 値と一致しているか", "隔離先 output が用意されているか"],
        "use_case_role": "問題行を通常出力から分けて保全する役割",
    },
    "human_review": {
        "plain": "レビューが必要な行にステータス、キュー、理由 JSON を付与します。完全自動化せず、人が確認する工程をパイプライン上に明示するノードです。",
        "input": "gate_status や validation_status など、レビュー理由になる列を持つ行。",
        "output": "`review_status`, `review_queue`, `review_reason_json` を追加します。",
        "processing": ["reasonColumns を読み、レビュー理由を JSON にまとめる", "queue と queueColumn を設定する", "createReviewItems=true の場合は上限内でレビュー item 作成対象にする"],
        "design": ["confidence_gate / validate の後に置く", "queue を業務チーム別に分けると運用しやすい", "reviewItemLimit で大量発生時の影響を抑える"],
        "pitfalls": ["理由列が空だとレビュー担当が判断できない", "createReviewItems を安易に有効化すると大量 item ができる", "review_status を output 契約に含めないと後で進捗を追えない"],
        "checklist": ["レビュー理由が具体的か", "キュー名が運用チームと一致しているか", "レビュー後の戻し先や再実行手順があるか"],
        "use_case_role": "人が判断すべき行をレビューキューへつなぐ役割",
    },
    "route_by_condition": {
        "plain": "条件に応じて route key を付与し、必要なら特定ルートだけを通します。DAG 上で論理分岐を表現するためのノードです。",
        "input": "rules[].column に指定する判定列。",
        "output": "`routeColumn`（例: route_key）を追加します。filter_route mode では selected route の行だけ通します。",
        "processing": ["rules を上から順番に評価する", "最初に一致した rule の route を routeColumn に入れる", "一致しなければ defaultRoute を使う"],
        "design": ["document_type、gate_status、validation_status などで処理経路を分ける", "annotate mode で route を付けてから、下流で route ごとに filter すると読みやすい", "defaultRoute を必ず意味のある名前にする"],
        "pitfalls": ["rule 順序で結果が変わる", "defaultRoute を放置すると想定外行が見えにくい", "filter_route にすると選ばれなかった行は下流へ行かない"],
        "checklist": ["各 route の後続処理が存在するか", "defaultRoute の件数を監視するか", "rule の評価順が意図通りか"],
        "use_case_role": "状態や文書種別に応じて処理ルートを決める役割",
    },
    "sample_compare": {
        "plain": "変更前後の列ペアを比較し、差分 JSON と変更件数を出します。移行検証、マッピング変更確認、抽出ロジックの回帰確認に使います。",
        "input": "`pairs[].beforeColumn` と `pairs[].afterColumn`。",
        "output": "`diff_json`, `changed_fields`, `changed_field_count` を追加します。",
        "processing": ["pairs ごとに before / after を比較する", "差分のある field を changed_fields にまとめる", "詳細差分を diff_json に出す"],
        "design": ["新旧パイプラインの結果を join した後に置く", "changed_field_count が 0 であるべきテストデータを用意する", "重要フィールドだけを pairs に入れて noise を減らす"],
        "pitfalls": ["型や空白が違うだけでも差分になる場合がある", "before / after の粒度が揃っていないと比較にならない", "大量列を比較すると diff_json が読みにくくなる"],
        "checklist": ["比較前に normalize が必要か", "before / after が同じエンティティの行か", "差分許容ルールを決めたか"],
        "use_case_role": "変更前後の結果差分を構造化して確認する役割",
    },
    "quality_report": {
        "plain": "欠損率、検証サマリー、品質メトリクスを行単位またはデータセット単位で出します。運用監視やリリース前確認のためのレポートノードです。",
        "input": "任意の上流行。columns を指定すると対象列を絞れます。",
        "output": "`quality_report_json`, `missing_rate_json`, `validation_summary_json` を追加します。",
        "processing": ["対象列の欠損・代表的な品質指標を計算する", "validation_status など既存品質列があればサマリー化する", "outputMode に応じて行ごとまたは dataset summary として出す"],
        "design": ["output 直前に置くと納品前品質を記録できる", "union 後に置くと source 別の欠損差を見つけやすい", "dashboard に載せる列は JSON から必要項目を後段で展開する"],
        "pitfalls": ["quality_report は問題を直さない", "columns を空にすると対象が広くなり JSON が大きくなる", "dataset_summary は行粒度が変わるため下流設計に注意する"],
        "checklist": ["監視したい列に絞っているか", "summary と row_summary のどちらが必要か", "品質低下時のアクションが決まっているか"],
        "use_case_role": "処理結果の品質を数値と JSON で記録する役割",
    },
    "output": {
        "plain": "パイプラインの最終結果を managed Work table へ書き込みます。下流利用者に見せる列、書き込みモード、ClickHouse engine 設定を確定する出口です。",
        "input": "最終整形済みの上流行。output columns を指定する場合は sourceColumn が存在する必要があります。",
        "output": "ClickHouse 上の managed Work table。columns が空なら上流列をそのまま、指定時は定義した列だけを書き込みます。",
        "processing": ["columns で出力列を決める", "writeMode に従って replace / append / scd2_merge する", "engine と orderBy に従って保存先テーブルを作る"],
        "design": ["最終契約列だけを columns に明示すると利用者に優しい", "append は重複対策、replace は再計算、scd2_merge は履歴維持と使い分ける", "orderBy はよく絞るキーや時刻列を中心に設計する"],
        "pitfalls": ["columns が空だと途中のメタ列まで出る場合がある", "append で再実行すると同じ行が増える可能性がある", "scd2_merge は uniqueKeys と履歴列の整合が必要"],
        "checklist": ["出力列が利用者向けの契約になっているか", "writeMode が再実行時の期待と一致しているか", "orderBy と SCD2 設定をレビューしたか"],
        "use_case_role": "完成した行を保存し、利用者が参照できるテーブルにする役割",
    },
}


def role_sentence(step_type: str, display: str, category: str) -> str:
    if step_type in NODE_ROLE:
        return NODE_ROLE[step_type]
    cat = CATEGORY_LABELS.get(category, category)
    return f"{cat}カテゴリに属し、通常は上流 1 本から行ストリームを受け取り、列の追加・更新・フィルタ・注釈を行います。"


def stream_paragraph(step_type: str) -> str:
    if step_type == "input":
        return (
            "すべての下流 node は、ここで決まる列構成と行集合を前提に動きます。"
            "構造化テーブルだけでなく、OCR 系 graph では `drive_file` でファイル単位の行を作る入口にもなります。"
        )
    if step_type == "output":
        return (
            "Run 完了時に managed Work table が作成または置換され、medallion catalog や Dataset UI から参照できます。"
            "Preview では output 直前の列構成を確認するのが最終チェックになります。"
        )
    if step_type == "join":
        return (
            "canvas 上で左側・右側とみなす 2 本の edge を `join` に接続し、"
            "`leftKeys` / `rightKeys` と `selectColumns` で結合結果の形を決めます。"
        )
    if step_type == "union":
        return (
            "複数拠点・複数フォーマットの分岐を 1 つの学習・分析用ストリームにまとめるときに使います。"
            "列名が一致しない場合は欠損列を NULL で補完します。"
        )
    return (
        "請求書処理・CRM 連携・商品カタログ・増分 ETL など、業務ドメインごとに config の列名とルールを合わせることで、"
        "同じ node 型を再利用できます。Preview で列の増減を確認してから Run に進めてください。"
    )


def guide_for(step_type: str) -> dict[str, Any]:
    return NODE_DOC_GUIDES.get(
        step_type,
        {
            "plain": "上流行ストリームへ設定済みの処理を適用し、列の追加・更新・フィルタ・注釈を行います。",
            "input": "上流 1 本から行ストリームを受け取ります。",
            "output": "上流列を基準に、ノード固有の結果列または注釈列を追加します。",
            "processing": ["上流列を読み取る", "config に従って処理する", "Preview で確認できる行ストリームとして下流へ渡す"],
            "design": ["上流列が確定してから config を編集する", "行を落とす処理は Preview で件数影響を確認する", "output 前に validate / quality_report で結果を確認する"],
            "pitfalls": ["列名 typo は missing_upstream_columns warning で確認する", "行粒度が変わるノードは下流の join key に注意する", "一度に多くの設定を変えると原因調査が難しくなる"],
            "checklist": ["対象列が Preview で存在するか", "出力列名が下流と一致するか", "失敗行・低信頼行の扱いが決まっているか"],
            "use_case_role": "上流データを次の処理で扱いやすくする役割",
        },
    )


def bullet_lines(items: list[str]) -> str:
    return "\n".join(f"- {item}" for item in items)


def render_understanding_points(step_type: str, display: str, description: str, detail: str) -> str:
    guide = guide_for(step_type)
    lines = [
        "## まず理解するポイント\n",
        f"- **一言で言うと**: {description}",
        f"- **実務上の意味**: {guide['plain']}",
    ]
    if detail:
        lines.append(f"- **UI 上の詳細説明**: {detail}")
    lines.extend(
        [
            f"- **入力の見方**: {guide['input']}",
            f"- **出力の見方**: {guide['output']}",
            f"- **このノードの責務**: `{display}` は前後のノード全部を解決する万能処理ではなく、{guide['use_case_role']}に集中させると graph が読みやすくなります。",
        ]
    )
    return "\n".join(lines)


def render_io_contract(step_type: str) -> str:
    guide = guide_for(step_type)
    return f"""## 入出力契約を言葉で確認する

| 観点 | 内容 |
| --- | --- |
| 受け取るデータ | {guide['input']} |
| 返すデータ | {guide['output']} |
| 行数への影響 | {row_impact(step_type)} |
| 列数への影響 | {column_impact(step_type)} |

この表は、Config JSON を書く前の確認用です。特に **行数への影響** があるノードは、Preview の row_count を必ず見てください。行数が変わると下流の join、集計、output の期待値も変わります。
"""


def row_impact(step_type: str) -> str:
    if step_type in {"input", "output", "profile", "canonicalize", "redact_pii", "detect_language_encoding", "schema_inference", "entity_resolution", "unit_conversion", "relationship_extraction", "validate", "schema_mapping", "schema_completion", "confidence_gate", "human_review", "sample_compare", "quality_report"}:
        return "基本的には上流と同じ粒度です。ただし input / output は pipeline 境界なので、上流という概念が特殊です。"
    if step_type in {"extract_text", "excel_extract", "extract_table", "product_extraction", "json_extract"}:
        return "1 入力行から複数行へ増えることがあります。ファイル、JSON 配列、表明細を展開するためです。"
    if step_type in {"clean", "deduplicate", "partition_filter", "watermark_filter", "quarantine", "route_by_condition", "transform"}:
        return "設定により行を除外することがあります。annotate / filter 系 mode の違いに注意してください。"
    if step_type in {"union"}:
        return "複数 upstream の行数を足し合わせる方向に増えます。"
    if step_type in {"join", "enrich_join"}:
        return "キーの重複により増減します。右側キーが重複すると大きく増えることがあります。"
    if step_type == "snapshot_scd2":
        return "キーと変更履歴に応じて履歴行が増えます。"
    return "設定により変わります。Preview で row_count を確認してください。"


def column_impact(step_type: str) -> str:
    passthrough = {"profile", "clean", "normalize", "quarantine", "partition_filter", "watermark_filter"}
    if step_type in passthrough:
        return "基本的に上流列を維持します。値や行は変わる場合があります。"
    if step_type in {"output"}:
        return "columns を指定すると最終列だけに絞ります。空なら上流列を通します。"
    if step_type in {"transform", "schema_mapping"}:
        return "設定により列を選択、削除、追加、リネームします。"
    if step_type in {"join", "enrich_join", "union"}:
        return "複数入力の列を統合します。列衝突や欠損補完に注意します。"
    return "ノード固有の結果列・メタデータ列を追加します。"


def render_processing_flow(step_type: str, display: str) -> str:
    guide = guide_for(step_type)
    steps = guide["processing"]
    lines = [
        "## 処理の流れ\n",
        "```mermaid",
        "flowchart TD",
        '    A["上流データ / 設定"] --> B["1. 入力列を確認"]',
        f'    B --> C["2. {format_mermaid_label(steps[0])}"]',
        f'    C --> D["3. {format_mermaid_label(steps[1] if len(steps) > 1 else "config を適用")}"]',
        f'    D --> E["4. {format_mermaid_label(steps[2] if len(steps) > 2 else "下流へ渡す")}"]',
        f'    E --> F["{format_mermaid_label(display)} の出力"]',
        "```",
        "",
        "上の図は実装内部の厳密な関数呼び出しではなく、利用者が Config を読むための概念図です。どの列を読み、どの列を増やし、どの行が下流へ進むのかを確認するために使ってください。",
        "",
        bullet_lines(steps),
    ]
    return "\n".join(lines)


def render_config_reading(config: dict[str, Any]) -> str:
    if not config or list(config.keys()) == ["_raw"]:
        return """## 設定の考え方

このノードの UI 既定設定は空、または生成スクリプトで安全に構造化できない形式です。Inspector の Config UI で対象列を選び、Preview の warnings を見ながら最小構成から増やしてください。
"""
    lines = [
        "## 設定の考え方\n",
        "Config は「どの列を読むか」「どの列を作るか」「どの条件で行を残すか」を明示する場所です。既定値のまま動く場合でも、運用 graph では列名と mode の意図が分かるようにレビューしてください。",
        "",
        "| キー | 既定値 | 読み方 |",
        "| --- | --- | --- |",
    ]
    for key, value in config.items():
        if key == "_raw":
            continue
        default = json.dumps(value, ensure_ascii=False)
        if len(default) > 80:
            default = default[:77] + "..."
        lines.append(f"| `{key}` | `{default}` | {CONFIG_KEY_HINTS.get(key, 'このノード固有の設定値です。')} |")
    lines.append("")
    lines.append("設定を増やすときは、1 回の変更で 1 つの意図だけを変えると原因調査が簡単です。特に `mode`、`threshold`、`columns`、`keys` 系の変更は row_count と output schema に直結します。")
    return "\n".join(lines)


def render_design_patterns(step_type: str) -> str:
    guide = guide_for(step_type)
    return f"""## 設計パターン

{bullet_lines(guide['design'])}

### 前後に置くノードの考え方

- **前段**: 対象列を作るノード、行数を絞るノード、文字化けや表記揺れを直すノードを置くと `{step_type}` の設定が安定します。
- **後段**: `{step_type}` の出力をそのまま信じず、`validate`、`confidence_gate`、`quality_report`、`output` のどれかで結果確認や保存につなげます。
- **分岐**: 低信頼・検証失敗・対象外の行を残したい場合は、削除ではなく `route_by_condition` / `quarantine` / `human_review` を使って理由付きで分離します。
"""


def render_common_mistakes(step_type: str) -> str:
    guide = guide_for(step_type)
    return f"""## よくある間違い

{bullet_lines(guide['pitfalls'])}

Preview で見つけたいのは、最終成果物の見た目だけではありません。**列が存在するか、行数が想定通りか、低信頼・失敗・欠損の行が説明可能か** を確認します。
"""


def render_review_checklist(step_type: str) -> str:
    guide = guide_for(step_type)
    checks = guide["checklist"] + [
        "Preview の sample 行で正常系・境界値・欠損値を見たか",
        "Run 後に見るべき row_count / error_sample / output schema が分かっているか",
        "このノードの設定変更が downstream の output 契約を壊さないか",
    ]
    return f"""## レビュー観点チェックリスト

{bullet_lines([f'[ ] {item}' for item in checks])}
"""


def pick_related(step_type: str, all_types: list[str]) -> list[str]:
    if step_type in DEFAULT_RELATED:
        return DEFAULT_RELATED[step_type]
    # heuristic neighbors by category order in catalog
    idx = all_types.index(step_type)
    picks = []
    for j in (-2, -1, 1, 2):
        if 0 <= idx + j < len(all_types):
            other = all_types[idx + j]
            if other != step_type:
                picks.append(other)
    if "output" not in picks and step_type != "output":
        picks.append("output")
    if step_type != "input" and "input" not in picks:
        picks.insert(0, "input")
    return picks[:5]


def mermaid_pipeline(step_type: str, display: str, upstream_desc: str) -> str:
    if step_type == "input":
        flow = "DS[(データセット / Work table)] --> IN[input]"
        tail = "IN --> N1[下流ノード...]"
    elif step_type == "output":
        flow = "UP[直前ノード] --> OUT[output]"
        tail = "OUT --> CH[(ClickHouse 出力テーブル)]"
    elif step_type == "union":
        flow = "A[input 系] --> U[union]\nB[input 系] --> U\nC[任意の分岐] --> U"
        tail = "U --> N1[clean / schema 等]"
    elif step_type == "join":
        flow = "L[左ストリーム] --> J[join]\nR[右ストリーム] --> J"
        tail = "J --> N1[validate / output]"
    elif step_type == "enrich_join":
        flow = "S[単一上流] --> EJ[enrich_join]\nDS2[(右側 dataset)] -.参照.-> EJ"
        tail = "EJ --> N1[transform / output]"
    else:
        flow = f"UP[上流 1 本] --> CUR[\"{display}\"]"
        tail = "CUR --> N1[後続処理]"
    flow = "\n    ".join(flow.splitlines())
    return f"""```mermaid
flowchart LR
    {flow}
    {tail}
```

{upstream_desc} に従ってエッジを接続してください。複数入力を 1 行ストリームにまとめる場合は `join` / `union` を使い、単一 upstream ノードの後ろに直接 2 本を刺さないでください。
"""


IO_MERMAID_LABELS: dict[str, tuple[str, str]] = {
    "input": ("外部 dataset / Work table / Drive file", "入力列 + file_* メタデータ"),
    "output": ("最終整形済み列", "ClickHouse managed Work table"),
    "extract_text": ("file_public_id, file_name", "text, page_number, confidence, layout_json"),
    "json_extract": ("JSON 文字列列 / raw_record_json", "JSONPath で展開した列"),
    "excel_extract": ("Drive Excel file ID", "sheet 行 + row_number + metadata"),
    "classify_document": ("text / normalized_text", "document_type, confidence, reason"),
    "extract_fields": ("OCR text / 本文列", "field 列 + evidence_json + field_confidence"),
    "llm_extract_fields": ("textColumn + contextColumns", "field 値 + confidence + evidence + llm_status"),
    "extract_table": ("区切り文字 / OCR layout text", "row_json, row_number, table_confidence"),
    "product_extraction": ("Drive file ID", "product_* item 行 + evidence + confidence"),
    "detect_language_encoding": ("textColumn", "language, encoding, normalized_text, mojibake_score"),
    "profile": ("任意の上流行", "同じ列構成 + run metadata"),
    "clean": ("汚れた行 / 欠損値", "クレンジング済み行（同じ列構成）"),
    "canonicalize": ("表記揺れのある値", "標準化値 + canonicalization_json"),
    "redact_pii": ("PII を含む可能性がある列", "redacted 列 + pii_detected + pii_types_json"),
    "deduplicate": ("keyColumns を持つ行", "duplicate_status, group_id, survivor_flag"),
    "normalize": ("形式が揺れた値", "標準形式の値（同じ列構成）"),
    "validate": ("検証対象列", "validation_status + validation_errors_json"),
    "schema_mapping": ("sourceColumn 群", "targetColumn 群 + mapping metadata"),
    "schema_completion": ("不足列のあるスキーマ", "補完済み targetColumn"),
    "schema_inference": ("サンプル行", "schema_inference_json + confidence"),
    "union": ("複数分岐の列（欠損は NULL）", "縦積み + source_node_id"),
    "join": ("左列群 + 右列群", "join 後の合成列"),
    "enrich_join": ("上流行 + 右側 dataset", "参照マスタで拡張された行"),
    "entity_resolution": ("名称 / vendor / brand 列", "entity_id + match_score + candidates_json"),
    "unit_conversion": ("valueColumn + unitColumn", "normalized value + normalized unit"),
    "relationship_extraction": ("関係を含む text", "relationships_json + relationship_count"),
    "transform": ("任意の上流行", "選択 / 変換 / 集計後の行"),
    "partition_filter": ("dateColumn / partitionKey", "範囲内の行のみ"),
    "watermark_filter": ("watermark column", "前回以降の増分行のみ"),
    "snapshot_scd2": ("uniqueKeys + updatedAtColumn", "valid_from/to + is_current + change_hash"),
    "confidence_gate": ("score / confidence 列", "gate_score + gate_status + gate_reason"),
    "quarantine": ("statusColumn を持つ行", "隔離対象または通過対象の行"),
    "human_review": ("レビュー理由列", "review_status + queue + reason_json"),
    "route_by_condition": ("条件判定列", "route_key / selected route"),
    "sample_compare": ("beforeColumn + afterColumn", "diff_json + changed_fields"),
    "quality_report": ("品質確認対象列", "quality_report_json + missing_rate_json"),
}


def mermaid_io(step_type: str, display: str) -> str:
    cols_in, cols_out = IO_MERMAID_LABELS.get(step_type, ("上流列", "処理後の列"))
    return f"""```mermaid
flowchart TB
    subgraph IN["入力列のイメージ"]
        direction TB
        I1["{cols_in}"]
    end
    subgraph NODE["{display}"]
        direction TB
        N1["config に基づく変換"]
    end
    subgraph OUT["出力列のイメージ"]
        direction TB
        O1["{cols_out}"]
    end
    IN --> NODE --> OUT
```

Preview では各 subgraph の列名がインスペクタの推奨スキーマと一致しているか確認します。欠損列は `missing_upstream_columns` 警告の対象になります。
"""


def sanitize_mermaid_id(label: str) -> str:
    """Mermaid node ID: alphanumeric + underscore, no leading digit."""
    s = re.sub(r"[^\w]+", "_", label.strip())
    s = re.sub(r"_+", "_", s).strip("_").lower()
    if not s:
        s = "node"
    if s[0].isdigit():
        s = f"n_{s}"
    return s


def format_mermaid_label(label: str) -> str:
    """Display label inside brackets (escape quotes)."""
    return label.replace('"', "'").strip()


def expand_step_token(token: str) -> list[str]:
    """Split 'quarantine / human_review' into parallel step names."""
    token = token.strip()
    if "/" in token:
        return [p.strip() for p in token.split("/") if p.strip()]
    return [token]


def parse_linear_chain(chain: str) -> list[str]:
    """Parse 'a → b → c' into step list, expanding slash branches inline as separate names."""
    chain = chain.replace("…", "...").strip()
    if chain.startswith("..."):
        chain = chain.replace("...", "上流処理", 1)
    parts: list[str] = []
    for segment in re.split(r"\s*→\s*", chain):
        segment = segment.strip()
        if not segment:
            continue
        parts.extend(expand_step_token(segment))
    return parts


def mermaid_from_linear_steps(steps: list[str]) -> str:
    if not steps:
        return "```mermaid\nflowchart LR\n    EMPTY[DAG]\n```\n"
    lines = ["```mermaid", "flowchart LR"]
    ids = [sanitize_mermaid_id(s) for s in steps]
    for step, nid in zip(steps, ids):
        lines.append(f'    {nid}["{format_mermaid_label(step)}"]')
    for i in range(len(ids) - 1):
        lines.append(f"    {ids[i]} --> {ids[i + 1]}")
    lines.append("```")
    return "\n".join(lines) + "\n"


def mermaid_from_fan_in(lines: list[str]) -> str:
    """Parse union-style ASCII DAG with ┐ ┼ ┘."""
    sources: list[str] = []
    tail_chain: list[str] = []
    for raw in lines:
        line = raw.strip()
        if "┼" in line:
            left, right = line.split("┼", 1)
            right = right.lstrip("→").strip()
            if left.strip():
                sources.append(left.replace("─", "").replace("┐", "").strip())
            tail_chain = parse_linear_chain(right)
        elif line.endswith("┐") or "┐" in line:
            sources.append(line.replace("─", "").replace("┐", "").strip())
        elif line.endswith("┘") or "┘" in line:
            sources.append(line.replace("─", "").replace("┘", "").strip())
        elif "→" in line:
            tail_chain = parse_linear_chain(line)
    if not tail_chain and sources:
        tail_chain = ["output"]
    merge_id = sanitize_mermaid_id(tail_chain[0]) if tail_chain else "merge"
    merge_label = tail_chain[0] if tail_chain else "merge"
    out_lines = ["```mermaid", "flowchart LR"]
    for src in sources:
        sid = sanitize_mermaid_id(src)
        out_lines.append(f'    {sid}["{format_mermaid_label(src)}"] --> {merge_id}')
    if tail_chain:
        ids = [sanitize_mermaid_id(s) for s in tail_chain]
        for step, nid in zip(tail_chain, ids):
            out_lines.append(f'    {nid}["{format_mermaid_label(step)}"]')
        for i in range(len(ids) - 1):
            out_lines.append(f"    {ids[i]} --> {ids[i + 1]}")
    else:
        out_lines.append(f'    {merge_id}["{format_mermaid_label(merge_label)}"]')
    out_lines.append("```")
    return "\n".join(out_lines) + "\n"


def mermaid_from_branching_chain(chain: str) -> str:
    """
    Handle '… → a → b → x / y → output' with parallel slash in the middle.
    """
    chain = chain.replace("…", "...").strip()
    prefix = ""
    if chain.startswith("..."):
        prefix = "上流処理"
        chain = chain[3:].lstrip("→").strip()
    segments = [s.strip() for s in re.split(r"\s*→\s*", chain) if s.strip()]
    out_lines = ["```mermaid", "flowchart LR"]
    prev_ids: list[str] = []
    if prefix:
        pid = sanitize_mermaid_id(prefix)
        out_lines.append(f'    {pid}["{format_mermaid_label(prefix)}"]')
        prev_ids = [pid]
    for seg in segments:
        branches = expand_step_token(seg)
        branch_ids = []
        for b in branches:
            bid = sanitize_mermaid_id(b)
            out_lines.append(f'    {bid}["{format_mermaid_label(b)}"]')
            branch_ids.append(bid)
            for pid in prev_ids:
                out_lines.append(f"    {pid} --> {bid}")
        prev_ids = branch_ids
    out_lines.append("```")
    return "\n".join(out_lines) + "\n"


def dag_to_mermaid(dag: str) -> str:
    """Convert text DAG in SCENARIO_DB to an equivalent Mermaid flowchart."""
    dag = dag.strip()
    lines = [ln for ln in dag.splitlines() if ln.strip()]
    if any("┐" in ln or "┼" in ln or "┘" in ln for ln in lines):
        return mermaid_from_fan_in(lines)
    single = " ".join(lines)
    if "/" in single and "→" in single:
        return mermaid_from_branching_chain(single)
    steps = parse_linear_chain(single)
    return mermaid_from_linear_steps(steps)


def render_use_case(step_type: str, display: str, index: int, key: str) -> str:
    sc = SCENARIO_DB[key]
    dag_mermaid = dag_to_mermaid(sc["dag"])
    role = guide_for(step_type)["use_case_role"]
    return f"""### 例{index}：{sc['title']}

**シナリオ**

{sc['scenario']} 以下の DAG では **`{step_type}`**（{display}）がこの流れの中核になります。

**このノードの具体的な役割**

`{step_type}` はこの例で、{role}を担います。前段で必要な列を作り、後段で検証・分岐・出力できるようにするのが目的です。ユースケース全体を理解するときは、「このノードが何を増やすか」「どの行を通すか」「失敗時にどの列で理由を残すか」を確認してください。

**推奨 DAG**

```
{sc['dag']}
```

{dag_mermaid}
**設定の要点**

- {sc['bullets']}
- Flow Builder の `defaultConfig` を起点に、列名は上流 Preview で実在確認してから編集する。
- 初回は maxRows / sampleLimit を小さくし、Draft Run Preview で行数とエラー sample を確認する。

**期待される出力**

{sc['output']}
"""


def preview_section(step_type: str, display: str) -> str:
    heavy = step_type in {
        "extract_text",
        "llm_extract_fields",
        "product_extraction",
        "excel_extract",
    }
    manual = "手動 Preview（Manual preview）になりやすい" if heavy else "config 保存後に自動 Preview される場合がある"
    extra = ""
    if step_type == "llm_extract_fields":
        extra = "\n\n詳細は [LLM ノード設計](../data-pipeline-llm-node.md) を参照してください。コストと latency は maxRows・maxInputChars に直結します。"
    if step_type == "extract_text":
        extra = "\n\nOCR は [Draft Run Preview](../data-pipeline-draft-run-preview.md) で段階確認するのが安全です。"
    return f"""## Preview / Run の注意

- **Preview**: {manual}。{display} では、まず 10〜50 行程度で列の増減とエラー sample を確認してください。
- **Draft Run Preview**: 重いステップを含む場合、本番 Run 前に部分グラフの実行結果を確認します。
- **Run**: Publish 済みバージョンのみスケジュール実行されます。upstream の `{step_type}` より前のノードが失敗すると当該行は進みません。
- **コスト**: 抽出・LLM・OCR 系は行数 × トークン/ページ課金に注意し、partition / watermark で対象行を絞ってから掛けます。{extra}
"""


def troubleshoot_items(step_type: str, display: str) -> str:
    items = [
        f"**Preview が空**: 上流の列名が config と一致しているか、`missing_upstream_columns` 警告を確認する。",
        f"**行数が想定より少ない**: {display} の filter / gate / quarantine 設定で落としていないか、partition・watermark の境界値を見直す。",
        f"**Graph 保存エラー**: upstream 本数（input=0, join=2, union=2+）と、output へ到達不能な分岐がないかを確認する。",
        f"**Run は成功だがテーブルが古い**: output の writeMode と orderBy、スケジュールの重複 skip 条件（前 Run pending）を確認する。",
    ]
    if step_type == "join":
        items[2] = "**結合結果が膨らむ**: leftKeys/rightKeys の粒度が粗すぎないか、joinType と joinStrictness を確認する。"
    if step_type == "llm_extract_fields":
        items[1] = "**抽出が空**: textColumn の中身、maxInputChars 切り詰め、confidenceThreshold によるフィルタを確認する。"
    return "\n".join(f"{i+1}. {t}" for i, t in enumerate(items))


def render_markdown(
    entry: dict[str, Any],
    display: str,
    description: str,
    detail: str,
    config: dict[str, Any],
    all_types: list[str],
    names: dict[str, str],
) -> str:
    step_type = entry["step_type"]
    category = entry["category"]
    upstream_desc, min_up, exact_up = upstream_spec(step_type)
    cat_label = CATEGORY_LABELS.get(category, category)
    exec_path = EXECUTION_PATHS.get(category, "")
    role = role_sentence(step_type, display, category)
    scenarios = STEP_SCENARIOS.get(step_type, ("crm_sync", "invoice_ocr", "catalog_pim"))
    related = pick_related(step_type, all_types)
    related_links = "\n".join(
        f"- [{names.get(t, t)}](./{slug_for(t)})" for t in related
    )
    # cache display names once in main instead - fix below in main pass
    use_cases = "\n\n".join(
        render_use_case(step_type, display, i + 1, scenarios[i]) for i in range(3)
    )
    config_json = json.dumps(config, ensure_ascii=False, indent=2)
    lines: list[str] = []
    lines.append(f"# {display}（`{step_type}`）\n")
    lines.append("## メタ情報\n")
    lines.append(f"- **カテゴリ**: {cat_label}（`{category}`）")
    lines.append(f"- **実行経路**: {exec_path}")
    lines.append(f"- **upstream**: {upstream_desc}")
    if exact_up is not None:
        lines.append(f"- **upstream 本数（検証）**: 最小 {min_up} / ちょうど {exact_up} 本")
    elif min_up is not None and min_up > 0:
        lines.append(f"- **upstream 本数（検証）**: 最小 {min_up} 本")
    lines.append("- **関連ドキュメント**: ")
    lines.append(related_doc_links(step_type))
    lines.append("")
    lines.append("## このノードでできること\n")
    lines.append(
        f"**{display}**（`{step_type}`）は、HaoHao Data Pipeline Block Library に登録される処理ステップです。"
        f"{role} 設定は Flow Builder の Inspector（Config UI / Config JSON）で編集し、Preview で最大 100 行程度のサンプルを確認できます。"
    )
    lines.append("")
    if description:
        lines.append(f"UI の短い説明では「{description}」と表現されています。")
        lines.append("")
    if detail:
        lines.append(f"もう少し具体的には、{detail}")
        lines.append("")
    lines.append(stream_paragraph(step_type))
    lines.append("")
    lines.append(render_understanding_points(step_type, display, description or display, detail))
    lines.append("")
    lines.append("## いつ使うか / 使わない方がよい場合\n")
    lines.append("### 使うとよい場面\n")
    for b in when_use_bullets(step_type, display):
        lines.append(f"- {b}")
    lines.append("")
    lines.append("### 使わない方がよい場面\n")
    for b in when_not_bullets(step_type, display):
        lines.append(f"- {b}")
    lines.append("")
    lines.append("## パイプライン上の位置づけ\n")
    lines.append(mermaid_pipeline(step_type, display, upstream_desc))
    lines.append("")
    lines.append(render_processing_flow(step_type, display))
    lines.append("")
    lines.append(render_io_contract(step_type))
    lines.append("")
    lines.append("## 入出力のイメージ\n")
    lines.append(mermaid_io(step_type, display))
    lines.append("")
    lines.append("## 設定（Config）\n")
    lines.append("UI の既定値は `DataPipelineFlowBuilder` の `defaultConfig` に由来します。\n")
    lines.append(config_table(config))
    lines.append(render_config_reading(config))
    lines.append("")
    lines.append("## 設定例（JSON）\n")
    lines.append("```json")
    lines.append(config_json)
    lines.append("```\n")
    lines.append(preview_section(step_type, display))
    lines.append("")
    lines.append("## Graph 制約と接続のコツ\n")
    lines.append(graph_tips(step_type, display, upstream_desc))
    lines.append("")
    lines.append(render_design_patterns(step_type))
    lines.append("")
    lines.append(render_common_mistakes(step_type))
    lines.append("")
    lines.append("## ユースケース\n")
    lines.append(use_cases)
    lines.append("")
    lines.append("## よく一緒に使うノード\n")
    lines.append(related_links)
    lines.append("")
    lines.append(render_review_checklist(step_type))
    lines.append("")
    lines.append("## トラブルシュート\n")
    lines.append(troubleshoot_items(step_type, display))
    lines.append("")
    lines.append("## 関連資料\n")
    lines.append(related_doc_links(step_type))
    lines.append("")
    # Pad with operational notes to exceed 150 lines when templates are compact
    lines.append("## 運用上の補足\n")
    lines.append(operational_notes(step_type, display))
    return "\n".join(lines)


def when_use_bullets(step_type: str, display: str) -> list[str]:
    guide = guide_for(step_type)
    common = [
        f"{guide['use_case_role']}が必要で、Config で参照する列・キー・mode を説明できるとき。",
        f"出力の期待値を下流ノードや利用者に説明でき、Preview でサンプル確認できるとき。",
        "同じ処理をスケジュール Run で繰り返し実行し、ClickHouse 上のテーブルを更新したいとき。",
        "上流ノードまで含めた部分グラフを Draft Run Preview で検証済みのとき。",
    ]
    specific = {
        "watermark_filter": ["前回実行時刻以降だけを増分取り込みしたいとき。"],
        "union": ["複数拠点・複数フォーマットのデータを縦に積み、後段で一括クレンジングするとき。"],
        "join": ["2 系統の行ストリームをキーで横に広げたいとき。"],
    }
    return specific.get(step_type, []) + common


def when_not_bullets(step_type: str, display: str) -> list[str]:
    guide = guide_for(step_type)
    return [
        "単一の SQL や Notebook で十分に表現でき、GUI で管理するメリットが小さいとき。",
        f"{display} が前提にする入力列・キー・ファイル参照をまだ用意できていないとき。",
        f"上流の列が未確定のまま {display} の config を大量に書き、Preview を何度も再実行しているとき（先に profile や schema_inference を推奨）。",
        "1 回きりの ad-hoc 分析だけが目的で、スケジュール運用や権限分離が不要なとき。",
        "グラフ上で upstream 本数の制約を満たせない（join/union/input のルール違反）とき。",
    ]


def graph_tips(step_type: str, display: str, upstream_desc: str) -> str:
    return f"""- {upstream_desc}
- output ノードへ到達するパスを必ず 1 本以上確保する（孤立分岐は Run 対象外になりやすい）。
- {display} の直後に **validate** や **confidence_gate** を置くと、本番 output 前にビジネスルール違反を検知しやすい。
- 右側データが別 dataset の場合は **join** ではなく **enrich_join** を使う。
- 複数 input をそのまま次ノードに接続せず、**union** / **join** で明示的に合流する。
"""


def operational_notes(step_type: str, display: str) -> str:
    paras = [
        f"### 監視とメタデータ\n\n"
        f"Run 後は `data_pipeline_run_steps` に `{step_type}` の row_count と error_sample が記録されます。"
        f"急激な row_count の減少は filter 系、増加は join のカーディナリティ疑いを示します。",
        f"### 権限とテナント\n\n"
        f"{display} が参照する dataset / ファイルはテナント境界を跨ぎません。"
        f"input / enrich_join の publicId は同一テナント内のリソースを指定してください。",
        f"### バージョニング\n\n"
        f"Publish 前のバージョンは Preview 専用です。本番スケジュールが参照するのは Published の graph のみです。"
        f"config 変更時は差分を JSON でレビューし、下流の output スキーマへの影響を確認してください。",
        f"### テスト戦略\n\n"
        f"代表行（正常・境界・文字化け・欠損キー）を 3〜5 件含むサンプル dataset を用意し、"
        f"{step_type} 単体ではなく「上流 2 ホップ + 当ノード + validate」までを Preview するのが効率的です。",
    ]
    extra = [
        "列名変更は下流すべてに波及するため、schema_mapping で一度だけリネームするパターンが安全です。",
        "スケジュール Run が skip された場合は前回 Run が pending/processing の可能性があります。manual 再実行前に状態を確認してください。",
        "品質系ノードを連続させるときは、annotate モードで行を落とさずにから、最後に quarantine で物理分離する設計がトレースしやすいです。",
    ]
    out = "\n\n".join(paras)
    for i, e in enumerate(extra):
        out += f"\n\n- （補足 {i+1}）{e}"
    return out


def main() -> int:
    catalog = parse_catalog()
    names = parse_i18n_map("step")
    descriptions = parse_i18n_map("stepDescriptions")
    details = parse_i18n_map("stepDetails")
    configs = parse_default_configs()
    OUTPUT_DIR.mkdir(parents=True, exist_ok=True)
    all_types = [e["step_type"] for e in catalog]
    created = 0
    errors: list[str] = []
    for entry in catalog:
        st = entry["step_type"]
        display = names.get(st, st)
        description = descriptions.get(st, "")
        detail = details.get(st, "")
        config = configs.get(st, {})
        if st not in configs and st != "profile":
            errors.append(f"missing defaultConfig for {st}")
        try:
            body = render_markdown(entry, display, description, detail, config, all_types, names)
            path = OUTPUT_DIR / slug_for(st)
            path.write_text(body, encoding="utf-8")
            created += 1
        except Exception as exc:  # noqa: BLE001
            errors.append(f"{st}: {exc}")
    print(f"created={created} dir={OUTPUT_DIR}")
    if errors:
        print("errors:")
        for e in errors:
            print(" ", e)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
