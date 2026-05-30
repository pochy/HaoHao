/*
 * Retail Data Pipeline smoke scenarios.
 *
 * Scenario: retail_promo_inventory
 *
 * 業務課題:
 * 日本の食品スーパーやドラッグストアでは、POS売上、店舗別在庫、販促カレンダーが
 * 別々の帳票やシステムで見られがちです。チラシ、エンド陳列、値引きで売上が伸びても、
 * 店舗側では欠品、日配品の売れ残り、閉店前の値引き遅れが同時に起きます。
 *
 * 3つのソースデータ:
 * 1. 日次POS売上
 *    店舗、商品、営業日、販売数、売上金額、値引金額、来店客数を持ちます。
 *    店舗名や商品名は日本語表記で、実運用に近い店舗別・商品別粒度です。
 * 2. 店舗別在庫スナップショット
 *    店舗、商品、営業日、システム在庫、実在庫、入荷予定数、賞味期限までの日数を
 *    持ちます。日配品の期限切れリスクと欠品リスクを同時に見ます。
 * 3. 販促カレンダー
 *    店舗、商品、営業日、販促種別、値引率、チラシ掲載有無、エンド陳列有無を
 *    持ちます。販促種別は「チラシ」「値引き」「エンド陳列」「通常」です。
 *
 * JOIN設計:
 * - JOIN 1: 日次POS売上 × 店舗別在庫スナップショット
 *   店舗、商品、営業日でJOINし、売れているのに在庫が薄い商品や、在庫が残って
 *   いるのに賞味期限が近い商品を見つけます。
 * - JOIN 2: 上記結果 × 販促カレンダー
 *   同じキーで販促文脈を付与し、販促による販売増と欠品・売れ残りを同時に見ます。
 *
 * 変換・正規化ノード:
 * - POS売上の店舗名、商品名、営業日、販売数、売上金額、値引金額を正規化。
 * - POS売上の欠損補正とマイナス値のクレンジング。
 * - 在庫データの店舗名、商品名、営業日、在庫数、入荷予定数、期限日数を正規化。
 * - 在庫データの欠損補正と負数在庫のクレンジング。
 * - 販促表記、値引率、チラシ/エンド陳列フラグを正規化。
 * - 店舗向けアクション項目を補完。
 *
 * 検証ノード:
 * - 入力データ品質検証:
 *   店舗、商品、営業日、販売数が欠けていないか、販売数が妥当な範囲かを検証します。
 * - 小売業務ルール検証:
 *   値引率、賞味期限までの日数、実在庫が業務上妥当な範囲かを検証します。
 *
 * 評価ノード:
 * - 販促と在庫の評価:
 *   店舗、商品、販促種別、値引率、実在庫、期限日数、アクション優先度の欠損率を
 *   quality_report で確認します。
 *
 * 2つの出力:
 * - 店舗向け補充・値引きアクション:
 *   店舗、商品、販売数、実在庫、入荷予定、期限日数、推奨アクションを出力します。
 * - 本部向け販促効果確認:
 *   販促種別、店舗、商品、売上、値引金額、値引率、チラシ/エンド陳列フラグ、
 *   検証ステータス、品質レポートを出力します。
 *
 * Scenario: retail_product_catalog_quality
 *
 * 業務課題:
 * 日本の小売業では、商品部が作る商品登録依頼の「神エクセル」、ECモール向けの
 * カテゴリーマスター、EC販売・検索・返品実績が分断されがちです。その結果、
 * 商品説明や検索キーワードの不足、楽天/Amazon風カテゴリとの不一致、返品率が高い
 * 商品の説明不足が見落とされます。
 *
 * 3つのソースデータ:
 * 1. 商品情報がある神エクセル
 *    商品部が管理する商品登録依頼を想定します。JANコード、商品名、メーカー、
 *    ブランド、規格容量、入数、売価、税区分、温度帯、社内大分類、社内中分類、
 *    社内小分類、推奨カテゴリID、商品説明、検索キーワード、EC掲載フラグ、
 *    販売開始日を持ちます。ヘッダーは日本語ですが、抽出後はパイプラインで扱いやすい
 *    安定した英字キーへ揃えます。
 * 2. ECカテゴリーマスター
 *    楽天やAmazonなどで扱う商品分類を参考に、大カテゴリ、中カテゴリ、小カテゴリを
 *    持ちます。食品・飲料、日用品、美容・コスメ、ベビー用品、家電、ペット用品、
 *    スポーツ・健康などを扱い、カテゴリID、必須属性、必須説明項目、カテゴリ優先度、
 *    モール向け分類ヒントを持ちます。
 * 3. EC販売・検索・返品実績
 *    商品の掲載品質を実績から判断するためのデータです。JANコード、直近30日PV、
 *    検索流入数、カート投入数、購入数、返品数、検索ヒットなし回数、主要検索語、
 *    レビュー平均、在庫切れ日数、CVR、返品率、検索ヒット不足率を持ちます。
 *
 * JOIN設計:
 * - JOIN 1: 商品神エクセル × ECカテゴリーマスター
 *   商品側の推奨カテゴリIDとカテゴリーマスターのカテゴリIDをJOINし、EC向けの
 *   大カテゴリ/中カテゴリ/小カテゴリ、必須属性、必須説明項目、モール分類ヒントを
 *   商品に付与します。
 * - JOIN 2: 上記結果 × EC販売・検索・返品実績
 *   JANコードでJOINし、カテゴリや説明文の品質を、PV、CVR、返品率、検索ヒット不足率
 *   などの実績と一緒に評価できるようにします。
 *
 * 変換・正規化ノード:
 * - 神エクセル抽出:
 *   日本語ヘッダーのExcelから商品行を抽出し、標準列へ揃えます。
 * - 商品コード正規化:
 *   JANコードの空白や記号を除去し、カテゴリIDを正規化します。
 * - 商品名・説明文正規化:
 *   商品名、メーカー、ブランド、商品説明、検索キーワードの余分な空白を整理します。
 * - 価格・EC掲載区分正規化:
 *   売価、入数、税区分、温度帯、EC掲載フラグを扱いやすい形にします。
 * - 商品マスター欠損補正:
 *   検索キーワードや商品説明が欠けている商品を、後段で検出できる値に補正します。
 * - カテゴリーマスター正規化:
 *   カテゴリID、大カテゴリ、中カテゴリ、小カテゴリ、カテゴリ優先度を整えます。
 * - EC実績指標正規化:
 *   PV、検索流入、カート投入、購入、返品、レビュー、在庫切れ、CVR、返品率、
 *   検索ヒット不足率を数値化します。
 * - EC実績欠損補正:
 *   検索語や率の欠損、範囲外値を補正します。
 * - 改善アクション補完:
 *   EC運用向けアクション、MD確認理由、品質スコア、カテゴリ見直しフラグを補完します。
 *
 * 検証ノード:
 * - 商品マスター品質検証:
 *   JANコード必須、JANコード一意、商品名必須、売価が妥当範囲、商品説明の有無を
 *   検証します。商品説明不足は警告として残し、改善対象として見えるようにします。
 * - ECカテゴリ・属性品質検証:
 *   EC大カテゴリ/中カテゴリ/小カテゴリ、必須属性、CVR、返品率が妥当かを検証します。
 *
 * 評価ノード:
 * - 商品掲載品質評価:
 *   JAN、商品名、ECカテゴリ、商品説明、検索キーワード、CVR、返品率、
 *   検索ヒット不足率、品質スコアの欠損率を quality_report で評価します。
 *
 * 2つの出力:
 * - EC運用向け商品掲載改善リスト:
 *   JAN、商品名、メーカー、ブランド、規格、価格、推奨ECカテゴリ、必須属性、
 *   必須説明項目、検索キーワード、主要検索語、品質スコア、推奨アクション、
 *   検証ステータス、品質レポートを出力します。
 * - 商品部MD向けカテゴリ見直しレポート:
 *   JAN、商品名、社内カテゴリ、ECカテゴリ、カテゴリ見直しフラグ、PV、購入数、
 *   CVR、返品率、在庫切れ日数、モール分類ヒント、MD確認理由を出力します。
 */
const retailPromoInventoryRowCount = 120
const retailProductCatalogQualityRowCount = 120

export function createRetailDataPipelineScenarios(deps) {
  const {
    uploadFile,
    createMinimalXLSX,
    node,
    outputNode,
    linearEdges,
    jsonRequest,
    createPublishedVersion,
    requestRun,
    waitForRun,
    findStep,
    frontendURL,
    created,
  } = deps

  async function uploadRetailPromoInventoryFiles(workspacePublicId) {
    const runId = Date.now()
    const stores = [
      { id: '東京駅前店', customerCount: 1280 },
      { id: '新宿西口店', customerCount: 1540 },
      { id: '池袋東口店', customerCount: 1360 },
      { id: '横浜みなと店', customerCount: 1180 },
      { id: '川崎駅前店', customerCount: 980 },
      { id: '大宮中央店', customerCount: 910 },
      { id: '千葉駅前店', customerCount: 870 },
      { id: '柏若柴店', customerCount: 760 },
      { id: '仙台一番町店', customerCount: 820 },
      { id: '大阪梅田店', customerCount: 1420 },
    ]
    const products = [
      { id: '鮭弁当', price: 598, perishable: true, baseUnits: 34 },
      { id: '幕の内弁当', price: 698, perishable: true, baseUnits: 28 },
      { id: 'おにぎり鮭', price: 158, perishable: true, baseUnits: 74 },
      { id: '牛乳1L', price: 228, perishable: true, baseUnits: 66 },
      { id: '食パン6枚切', price: 198, perishable: true, baseUnits: 52 },
      { id: '豆腐絹ごし', price: 98, perishable: true, baseUnits: 58 },
      { id: '卵10個パック', price: 268, perishable: true, baseUnits: 48 },
      { id: 'バナナ袋', price: 198, perishable: true, baseUnits: 44 },
      { id: 'カップ麺醤油', price: 168, perishable: false, baseUnits: 39 },
      { id: '緑茶ペット500ml', price: 118, perishable: false, baseUnits: 85 },
      { id: '洗濯洗剤詰替', price: 398, perishable: false, baseUnits: 24 },
      { id: 'トイレットペーパー12ロール', price: 498, perishable: false, baseUnits: 31 },
    ]
    const promoPatterns = [
      { type: 'チラシ', discountRate: 0.1, flyerFlag: 'はい', endcapFlag: 'はい' },
      { type: '値引き', discountRate: 0.2, flyerFlag: 'はい', endcapFlag: 'いいえ' },
      { type: 'エンド陳列', discountRate: 0.05, flyerFlag: 'いいえ', endcapFlag: 'はい' },
      { type: '通常', discountRate: 0, flyerFlag: 'いいえ', endcapFlag: 'いいえ' },
    ]
    const posSalesRows = []
    const inventoryRows = []
    const promotionRows = []
    for (const [storeIndex, store] of stores.entries()) {
      for (const [productIndex, product] of products.entries()) {
        const sequence = storeIndex * products.length + productIndex
        const promo = promoPatterns[sequence % promoPatterns.length]
        const promoLift = promo.discountRate === 0 ? 0 : Math.round(product.baseUnits * (promo.discountRate * 2.5))
        const unitsSold = product.baseUnits + promoLift + (storeIndex % 4) * 3 - (productIndex % 3)
        const grossSales = unitsSold * product.price
        const discountAmount = Math.round(grossSales * promo.discountRate)
        const physicalStock = Math.max(0, Math.round(product.baseUnits * 0.7) + (productIndex % 5) * 4 - (storeIndex % 3) * 3)
        const systemStock = physicalStock + (sequence % 7) - 3
        const inboundQty = product.perishable ? 12 + (sequence % 5) * 6 : 24 + (sequence % 4) * 12
        const daysToExpiry = product.perishable ? 1 + (sequence % 6) : 30 + (sequence % 20)
        posSalesRows.push({
          store_id: store.id,
          sku_id: product.id,
          business_date: '2026-05-25',
          units_sold: unitsSold,
          gross_sales: grossSales,
          discount_amount: discountAmount,
          customer_count: store.customerCount,
        })
        inventoryRows.push({
          store_id: store.id,
          sku_id: product.id,
          business_date: '2026-05-25',
          system_stock: Math.max(0, systemStock),
          physical_stock: physicalStock,
          inbound_qty: inboundQty,
          days_to_expiry: daysToExpiry,
        })
        promotionRows.push({
          store_id: store.id,
          sku_id: product.id,
          business_date: '2026-05-25',
          promo_type: promo.type,
          discount_rate: promo.discountRate,
          flyer_flag: promo.flyerFlag,
          endcap_flag: promo.endcapFlag,
        })
      }
    }
    const [posSales, inventory, promotion] = await Promise.all([
      uploadFile(workspacePublicId, `retail-pos-sales-japanese-${runId}.json`, 'application/json', JSON.stringify(posSalesRows, null, 2)),
      uploadFile(workspacePublicId, `retail-inventory-snapshot-japanese-${runId}.json`, 'application/json', JSON.stringify(inventoryRows, null, 2)),
      uploadFile(workspacePublicId, `retail-promotion-calendar-japanese-${runId}.json`, 'application/json', JSON.stringify(promotionRows, null, 2)),
    ])
    return { posSales, inventory, promotion }
  }

  async function uploadRetailProductCatalogQualityFiles(workspacePublicId) {
    const runId = Date.now()
    const categories = [
      { id: 'FOOD-RICE-PACKED', large: '食品・飲料', middle: '米・麺・パン', small: 'パックご飯', requiredAttributes: '内容量;原材料;保存方法;賞味期限', requiredDescriptions: '調理方法;保存方法;アレルゲン', priority: 95, marketplaceHint: 'Amazon:食品;楽天:食品/米・雑穀' },
      { id: 'FOOD-NOODLE-CUP', large: '食品・飲料', middle: '麺類', small: 'カップ麺', requiredAttributes: '内容量;味;アレルゲン;賞味期限', requiredDescriptions: '調理方法;原材料;栄養成分', priority: 92, marketplaceHint: 'Amazon:食品;楽天:食品/麺類' },
      { id: 'FOOD-DAIRY-MILK', large: '食品・飲料', middle: '乳製品', small: '牛乳', requiredAttributes: '内容量;成分;保存方法;消費期限', requiredDescriptions: '保存温度;成分無調整有無', priority: 90, marketplaceHint: 'Amazon:食品;楽天:食品/乳製品' },
      { id: 'DAILY-LAUNDRY-DETERGENT', large: '日用品', middle: '洗濯用品', small: '洗濯洗剤', requiredAttributes: '容量;香り;液性;対応素材', requiredDescriptions: '使用量目安;詰替可否;香り', priority: 88, marketplaceHint: 'Amazon:ドラッグストア;楽天:日用品/洗濯用品' },
      { id: 'DAILY-PAPER-TOILET', large: '日用品', middle: '紙製品', small: 'トイレットペーパー', requiredAttributes: 'ロール数;長さ;香り;シングルダブル', requiredDescriptions: '肌ざわり;保管サイズ', priority: 84, marketplaceHint: 'Amazon:日用品;楽天:日用品/紙製品' },
      { id: 'BEAUTY-SKIN-LOTION', large: '美容・コスメ', middle: 'スキンケア', small: '化粧水', requiredAttributes: '容量;肌タイプ;成分;無香料有無', requiredDescriptions: '使用方法;成分特徴;肌タイプ', priority: 86, marketplaceHint: 'Amazon:ビューティー;楽天:美容/スキンケア' },
      { id: 'BEAUTY-HAIR-SHAMPOO', large: '美容・コスメ', middle: 'ヘアケア', small: 'シャンプー', requiredAttributes: '容量;香り;髪質;詰替可否', requiredDescriptions: '使用方法;香り;髪悩み', priority: 83, marketplaceHint: 'Amazon:ビューティー;楽天:美容/ヘアケア' },
      { id: 'BABY-DIAPER-TAPE', large: 'ベビー用品', middle: 'おむつ', small: 'テープタイプ', requiredAttributes: 'サイズ;枚数;体重目安;素材', requiredDescriptions: 'サイズ目安;吸収力;肌ざわり', priority: 82, marketplaceHint: 'Amazon:ベビー;楽天:キッズ/おむつ' },
      { id: 'HOME-KITCHEN-KETTLE', large: '家電', middle: 'キッチン家電', small: '電気ケトル', requiredAttributes: '容量;消費電力;安全機能;保証', requiredDescriptions: '沸騰時間;安全機能;手入れ方法', priority: 80, marketplaceHint: 'Amazon:家電;楽天:家電/キッチン家電' },
      { id: 'HOME-STORAGE-CASE', large: 'ホーム・キッチン', middle: '収納用品', small: '収納ケース', requiredAttributes: 'サイズ;素材;容量;耐荷重', requiredDescriptions: '外寸;内寸;積み重ね可否', priority: 78, marketplaceHint: 'Amazon:ホーム;楽天:インテリア/収納' },
      { id: 'PET-FOOD-CAT', large: 'ペット用品', middle: '猫用品', small: 'キャットフード', requiredAttributes: '内容量;年齢;原材料;総合栄養食', requiredDescriptions: '対象年齢;原材料;給与量', priority: 81, marketplaceHint: 'Amazon:ペット;楽天:ペット/猫用品' },
      { id: 'SPORT-HEALTH-PROTEIN', large: 'スポーツ・健康', middle: '健康食品', small: 'プロテイン', requiredAttributes: '内容量;味;たんぱく質量;アレルゲン', requiredDescriptions: '飲み方;栄養成分;おすすめタイミング', priority: 79, marketplaceHint: 'Amazon:スポーツ;楽天:健康食品/プロテイン' },
    ]
    const categoryByID = new Map(categories.map((category) => [category.id, category]))
    const productTemplates = [
      { categoryID: 'FOOD-RICE-PACKED', name: '北海道産ゆめぴりかパックご飯', maker: '北海食品', brand: '北の食卓', spec: '180g×3食', price: 398, tax: '軽減税率', temp: '常温' },
      { categoryID: 'FOOD-NOODLE-CUP', name: '濃厚醤油カップ麺', maker: '東都食品', brand: '麺職人堂', spec: '92g', price: 168, tax: '軽減税率', temp: '常温' },
      { categoryID: 'FOOD-DAIRY-MILK', name: '成分無調整牛乳', maker: '関東乳業', brand: 'まきば便り', spec: '1000ml', price: 228, tax: '軽減税率', temp: '冷蔵' },
      { categoryID: 'DAILY-LAUNDRY-DETERGENT', name: '部屋干し対応洗濯洗剤詰替', maker: '桜ケミカル', brand: 'すっきりランドリー', spec: '1200g', price: 398, tax: '標準税率', temp: '常温' },
      { categoryID: 'DAILY-PAPER-TOILET', name: 'やわらかトイレットペーパー', maker: '日本紙業', brand: 'ふんわり生活', spec: '12ロール', price: 498, tax: '標準税率', temp: '常温' },
      { categoryID: 'BEAUTY-SKIN-LOTION', name: '敏感肌用しっとり化粧水', maker: '青葉製薬', brand: '素肌の森', spec: '500ml', price: 798, tax: '標準税率', temp: '常温' },
      { categoryID: 'BEAUTY-HAIR-SHAMPOO', name: '椿オイル配合シャンプー詰替', maker: '花町コスメ', brand: '椿しずく', spec: '800ml', price: 598, tax: '標準税率', temp: '常温' },
      { categoryID: 'BABY-DIAPER-TAPE', name: '赤ちゃん用紙おむつテープM', maker: 'ひよこ衛材', brand: 'やさしいベビー', spec: '64枚', price: 1480, tax: '標準税率', temp: '常温' },
      { categoryID: 'HOME-KITCHEN-KETTLE', name: '安全ロック付き電気ケトル', maker: '東日本家電', brand: '暮らし家電', spec: '1.0L', price: 2980, tax: '標準税率', temp: '常温' },
      { categoryID: 'HOME-STORAGE-CASE', name: '積み重ね収納ケース深型', maker: '住まい工房', brand: '片づけ上手', spec: '幅40cm', price: 1280, tax: '標準税率', temp: '常温' },
      { categoryID: 'PET-FOOD-CAT', name: 'まぐろ味キャットフード', maker: 'みどりペット', brand: 'ねこ日和', spec: '1.5kg', price: 980, tax: '標準税率', temp: '常温' },
      { categoryID: 'SPORT-HEALTH-PROTEIN', name: '国産大豆プロテイン抹茶味', maker: '健やかラボ', brand: 'からだ習慣', spec: '700g', price: 2480, tax: '軽減税率', temp: '常温' },
    ]
    const productHeader = ['JANコード', '商品名', 'メーカー', 'ブランド', '規格容量', '入数', '売価', '税区分', '温度帯', '社内大分類', '社内中分類', '社内小分類', '推奨カテゴリID', '商品説明', '検索キーワード', 'EC掲載フラグ', '販売開始日']
    const productRows = [productHeader]
    const performanceRows = []
    for (let index = 0; index < retailProductCatalogQualityRowCount; index += 1) {
      const template = productTemplates[index % productTemplates.length]
      const category = categoryByID.get(template.categoryID)
      const jan = String(4900000000000 + index).padStart(13, '0')
      const variant = Math.floor(index / productTemplates.length) + 1
      const productName = `${template.name} ${variant}`
      const sparseDescription = index % 9 === 0
      const keywords = `${category.large} ${category.middle} ${category.small} ${template.brand}`
      productRows.push([
        jan,
        productName,
        template.maker,
        template.brand,
        template.spec,
        String(1 + (index % 4)),
        String(template.price + (index % 5) * 20),
        template.tax,
        template.temp,
        category.large,
        category.middle,
        category.small,
        template.categoryID,
        sparseDescription ? '' : `${productName}は${category.small}カテゴリ向けの商品です。${category.requiredDescriptions}を確認できます。`,
        index % 7 === 0 ? '' : keywords,
        index % 11 === 0 ? '保留' : '掲載',
        `2026-06-${String((index % 28) + 1).padStart(2, '0')}`,
      ])
      const pageViews = 80 + (index % 20) * 17
      const searchVisits = 20 + (index % 15) * 9
      const purchases = 3 + (index % 12) * 2
      const returns = index % 10 === 0 ? 4 : index % 4
      performanceRows.push({
        jan_code: jan,
        product_page_views_30d: pageViews,
        search_visits_30d: searchVisits,
        add_to_cart_30d: purchases + 8 + (index % 6),
        purchases_30d: purchases,
        returns_30d: returns,
        no_result_searches_30d: index % 8 === 0 ? 12 : index % 5,
        top_search_term: `${template.name.split(/[ 　]/, 1)[0]} ${category.small}`,
        average_review: Number((3.2 + (index % 18) / 10).toFixed(1)),
        stockout_days_30d: index % 13 === 0 ? 5 : index % 3,
        conversion_rate: Number((purchases / pageViews).toFixed(4)),
        return_rate: Number((returns / Math.max(purchases, 1)).toFixed(4)),
        search_gap_rate: Number(((index % 8 === 0 ? 12 : index % 5) / Math.max(searchVisits, 1)).toFixed(4)),
      })
    }
    const [productExcel, categoryMaster, performance] = await Promise.all([
      uploadFile(workspacePublicId, `商品登録依頼_神エクセル_${runId}.xlsx`, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', createMinimalXLSX(productRows)),
      uploadFile(workspacePublicId, `ec-category-master-japanese-${runId}.json`, 'application/json', JSON.stringify(categories.map((category) => ({
        category_id: category.id,
        ec_large_category: category.large,
        ec_middle_category: category.middle,
        ec_small_category: category.small,
        required_attributes: category.requiredAttributes,
        required_description_items: category.requiredDescriptions,
        category_priority: category.priority,
        marketplace_hint: category.marketplaceHint,
      })), null, 2)),
      uploadFile(workspacePublicId, `ec-product-performance-japanese-${runId}.json`, 'application/json', JSON.stringify(performanceRows, null, 2)),
    ])
    return { productExcel, categoryMaster, performance }
  }

  function retailJSONInputNode(id, label, x, y, filePublicId, fields) {
    return node(id, 'input', label, x, y, {
      sourceKind: 'drive_file',
      inputMode: 'json',
      filePublicIds: [filePublicId],
      recordPath: '$',
      includeSourceMetadataColumns: true,
      includeRawRecord: false,
      fields,
    })
  }

  function retailPromoInventoryGraph(files, suffix) {
    /*
     * 課題:
     * 日本の食品スーパーやドラッグストアでは、POS、在庫、販促予定が別々に見られがちです。
     * チラシ・エンド陳列・値引きで売上が伸びても、店舗側では欠品、日配品の売れ残り、
     * 閉店前の値引き遅れが同時に起きます。このパイプラインは3つの運用データをJOINし、
     * 店舗向けの補充アクションと、本部向けの販促効果確認を分けて出力します。
     */
    return {
      nodes: [
        retailJSONInputNode('input_pos_sales', '日次POS売上', 60, 80, files.posSales.publicId, [
          { column: 'store_id', path: 'store_id' },
          { column: 'sku_id', path: 'sku_id' },
          { column: 'business_date', path: 'business_date' },
          { column: 'units_sold', path: 'units_sold' },
          { column: 'gross_sales', path: 'gross_sales' },
          { column: 'discount_amount', path: 'discount_amount' },
          { column: 'customer_count', path: 'customer_count' },
        ]),
        node('normalize_pos_sales', 'normalize', 'POS売上の正規化', 300, 80, {
          rules: [
            { column: 'store_id', operation: 'trim' },
            { column: 'store_id', operation: 'uppercase' },
            { column: 'sku_id', operation: 'trim' },
            { column: 'sku_id', operation: 'normalize_spaces' },
            { column: 'business_date', operation: 'to_date' },
            { column: 'units_sold', operation: 'round', precision: 0 },
            { column: 'gross_sales', operation: 'round', precision: 0 },
            { column: 'discount_amount', operation: 'round', precision: 0 },
            { column: 'customer_count', operation: 'round', precision: 0 },
          ],
        }),
        node('clean_pos_sales', 'clean', 'POS売上の欠損補正', 540, 80, {
          rules: [
            { operation: 'drop_null_rows', columns: ['store_id', 'sku_id', 'business_date'] },
            { operation: 'fill_null', column: 'discount_amount', value: 0 },
            { operation: 'clamp', column: 'units_sold', min: 0 },
            { operation: 'clamp', column: 'gross_sales', min: 0 },
          ],
        }),

        retailJSONInputNode('input_inventory', '店舗別在庫スナップショット', 60, 300, files.inventory.publicId, [
          { column: 'store_id', path: 'store_id' },
          { column: 'sku_id', path: 'sku_id' },
          { column: 'business_date', path: 'business_date' },
          { column: 'system_stock', path: 'system_stock' },
          { column: 'physical_stock', path: 'physical_stock' },
          { column: 'inbound_qty', path: 'inbound_qty' },
          { column: 'days_to_expiry', path: 'days_to_expiry' },
        ]),
        node('normalize_inventory', 'normalize', '在庫データの正規化', 300, 300, {
          rules: [
            { column: 'store_id', operation: 'trim' },
            { column: 'store_id', operation: 'uppercase' },
            { column: 'sku_id', operation: 'trim' },
            { column: 'sku_id', operation: 'normalize_spaces' },
            { column: 'business_date', operation: 'to_date' },
            { column: 'system_stock', operation: 'round', precision: 0 },
            { column: 'physical_stock', operation: 'round', precision: 0 },
            { column: 'inbound_qty', operation: 'round', precision: 0 },
            { column: 'days_to_expiry', operation: 'round', precision: 0 },
          ],
        }),
        node('clean_inventory', 'clean', '在庫データの欠損補正', 540, 300, {
          rules: [
            { operation: 'drop_null_rows', columns: ['store_id', 'sku_id', 'business_date'] },
            { operation: 'fill_null', column: 'inbound_qty', value: 0 },
            { operation: 'clamp', column: 'system_stock', min: 0 },
            { operation: 'clamp', column: 'physical_stock', min: 0 },
          ],
        }),

        node('join_sales_inventory', 'join', '売上と在庫を結合', 780, 180, {
          joinType: 'inner',
          joinStrictness: 'any',
          leftKeys: ['store_id', 'sku_id', 'business_date'],
          rightKeys: ['store_id', 'sku_id', 'business_date'],
          selectColumns: ['system_stock', 'physical_stock', 'inbound_qty', 'days_to_expiry'],
        }),

        retailJSONInputNode('input_promotion', '販促カレンダー', 780, 420, files.promotion.publicId, [
          { column: 'store_id', path: 'store_id' },
          { column: 'sku_id', path: 'sku_id' },
          { column: 'business_date', path: 'business_date' },
          { column: 'promo_type', path: 'promo_type' },
          { column: 'discount_rate', path: 'discount_rate' },
          { column: 'flyer_flag', path: 'flyer_flag' },
          { column: 'endcap_flag', path: 'endcap_flag' },
        ]),
        node('normalize_promotion', 'normalize', '販促表記の正規化', 1020, 420, {
          rules: [
            { column: 'store_id', operation: 'trim' },
            { column: 'store_id', operation: 'uppercase' },
            { column: 'sku_id', operation: 'trim' },
            { column: 'sku_id', operation: 'normalize_spaces' },
            { column: 'business_date', operation: 'to_date' },
            { column: 'promo_type', operation: 'lowercase' },
            { column: 'promo_type', operation: 'map_values', values: { 値引き: '値引き', チラシ: 'チラシ', エンド陳列: 'エンド陳列', 通常: '通常' } },
            { column: 'discount_rate', operation: 'round', precision: 4 },
            { column: 'flyer_flag', operation: 'uppercase' },
            { column: 'endcap_flag', operation: 'uppercase' },
          ],
        }),
        node('clean_promotion', 'clean', '販促データの欠損補正', 1260, 420, {
          rules: [
            { operation: 'drop_null_rows', columns: ['store_id', 'sku_id', 'business_date'] },
            { operation: 'fill_null', column: 'promo_type', value: '通常' },
            { operation: 'fill_null', column: 'discount_rate', value: 0 },
            { operation: 'clamp', column: 'discount_rate', min: 0, max: 0.8 },
          ],
        }),

        node('join_promotion_context', 'join', '販促情報を結合', 1500, 260, {
          joinType: 'left',
          joinStrictness: 'any',
          leftKeys: ['store_id', 'sku_id', 'business_date'],
          rightKeys: ['store_id', 'sku_id', 'business_date'],
          selectColumns: ['promo_type', 'discount_rate', 'flyer_flag', 'endcap_flag'],
        }),
        node('complete_operational_features', 'schema_completion', '店舗アクション項目を補完', 1740, 260, {
          rules: [
            { targetColumn: 'stockout_risk_band', method: 'literal', value: '店舗で確認' },
            { targetColumn: 'markdown_risk_band', method: 'literal', value: '日配品の値引き確認' },
            { targetColumn: 'recommended_action', method: 'literal', value: '発注数と閉店前値引きのタイミングを確認' },
            { targetColumn: 'action_priority_score', method: 'literal', value: '85' },
          ],
        }),
        node('validate_source_quality', 'validate', '入力データ品質を検証', 1980, 180, {
          statusColumn: 'source_quality_status',
          errorsColumn: 'source_quality_errors_json',
          rules: [
            { column: 'store_id', operator: 'required', severity: 'error' },
            { column: 'sku_id', operator: 'required', severity: 'error' },
            { column: 'business_date', operator: 'required', severity: 'error' },
            { column: 'units_sold', operator: 'range', min: 0, max: 10000, severity: 'error' },
          ],
        }),
        node('validate_retail_business_rules', 'validate', '小売業務ルールを検証', 2220, 180, {
          statusColumn: 'business_rule_status',
          errorsColumn: 'business_rule_errors_json',
          rules: [
            { column: 'discount_rate', operator: 'range', min: 0, max: 0.8, severity: 'error' },
            { column: 'days_to_expiry', operator: 'range', min: 0, max: 365, severity: 'warning' },
            { column: 'physical_stock', operator: 'range', min: 0, max: 100000, severity: 'error' },
          ],
        }),
        node('evaluate_promo_inventory_score', 'quality_report', '販促と在庫の評価', 2460, 180, {
          columns: ['store_id', 'sku_id', 'promo_type', 'discount_rate', 'physical_stock', 'days_to_expiry', 'action_priority_score'],
        }),
        outputNode(suffix, ['store_id', 'sku_id'], 'output_store_actions', 2700, 80, {
          displayName: `店舗向け補充・値引きアクション ${suffix}`,
          tableName: `retail_store_actions_${suffix}`,
          columns: [
            { sourceColumn: 'store_id' },
            { sourceColumn: 'sku_id' },
            { sourceColumn: 'business_date', type: 'date' },
            { sourceColumn: 'units_sold', type: 'number' },
            { sourceColumn: 'physical_stock', type: 'number' },
            { sourceColumn: 'inbound_qty', type: 'number' },
            { sourceColumn: 'days_to_expiry', type: 'number' },
            { sourceColumn: 'stockout_risk_band' },
            { sourceColumn: 'markdown_risk_band' },
            { sourceColumn: 'recommended_action' },
            { sourceColumn: 'action_priority_score', type: 'number' },
          ],
        }),
        outputNode(suffix, ['promo_type', 'store_id', 'sku_id'], 'output_hq_promo_effectiveness', 2700, 320, {
          displayName: `本部向け販促効果確認 ${suffix}`,
          tableName: `retail_hq_promo_effectiveness_${suffix}`,
          columns: [
            { sourceColumn: 'promo_type' },
            { sourceColumn: 'store_id' },
            { sourceColumn: 'sku_id' },
            { sourceColumn: 'business_date', type: 'date' },
            { sourceColumn: 'gross_sales', type: 'number' },
            { sourceColumn: 'discount_amount', type: 'number' },
            { sourceColumn: 'discount_rate', type: 'number' },
            { sourceColumn: 'flyer_flag' },
            { sourceColumn: 'endcap_flag' },
            { sourceColumn: 'source_quality_status' },
            { sourceColumn: 'business_rule_status' },
            { sourceColumn: 'quality_report_json' },
          ],
        }),
      ],
      edges: [
        ...linearEdges(['input_pos_sales', 'normalize_pos_sales', 'clean_pos_sales', 'join_sales_inventory']),
        ...linearEdges(['input_inventory', 'normalize_inventory', 'clean_inventory', 'join_sales_inventory']),
        { id: 'join_sales_inventory-join_promotion_context', source: 'join_sales_inventory', target: 'join_promotion_context' },
        ...linearEdges(['input_promotion', 'normalize_promotion', 'clean_promotion']),
        { id: 'clean_promotion-join_promotion_context', source: 'clean_promotion', target: 'join_promotion_context' },
        ...linearEdges(['join_promotion_context', 'complete_operational_features', 'validate_source_quality', 'validate_retail_business_rules', 'evaluate_promo_inventory_score']),
        { id: 'evaluate_promo_inventory_score-output_store_actions', source: 'evaluate_promo_inventory_score', target: 'output_store_actions' },
        { id: 'evaluate_promo_inventory_score-output_hq_promo_effectiveness', source: 'evaluate_promo_inventory_score', target: 'output_hq_promo_effectiveness' },
      ],
    }
  }

  function retailProductCatalogQualityGraph(files, suffix) {
    /*
     * 課題:
     * 日本の小売業では、商品部が管理する商品登録依頼の「神エクセル」と、
     * ECモール向けカテゴリーマスター、販売・検索・返品実績が別々に管理されがちです。
     * その結果、商品説明や検索キーワードの不足、楽天/Amazon風カテゴリとの不一致、
     * 返品率が高い商品の説明不足が見落とされます。このパイプラインは商品情報、
     * ECカテゴリーマスター、EC実績をJOINし、EC運用向け改善リストとMD向け分類見直し
     * レポートを分けて出力します。
     */
    return {
      nodes: [
        node('input_product_excel', 'input', '商品登録依頼の神エクセル', 60, 80, {
          sourceKind: 'drive_file',
          filePublicIds: [files.productExcel.publicId],
        }),
        node('extract_product_excel', 'excel_extract', '神エクセルから商品情報を抽出', 300, 80, {
          sourceFileColumn: 'file_public_id',
          sheetIndex: 0,
          headerRow: 1,
          columns: [
            'jan_code',
            'product_name',
            'maker_name',
            'brand_name',
            'spec_size',
            'pack_count',
            'list_price',
            'tax_type',
            'temperature_zone',
            'internal_large_category',
            'internal_middle_category',
            'internal_small_category',
            'category_id',
            'product_description',
            'search_keywords',
            'ec_listing_flag',
            'launch_date',
          ],
          includeSourceColumns: false,
          includeSourceMetadataColumns: true,
        }),
        node('normalize_product_codes', 'normalize', '商品コードを正規化', 540, 80, {
          rules: [
            { column: 'jan_code', operation: 'trim' },
            { column: 'jan_code', operation: 'remove_symbols' },
            { column: 'category_id', operation: 'trim' },
            { column: 'category_id', operation: 'uppercase' },
            { column: 'launch_date', operation: 'to_date' },
          ],
        }),
        node('normalize_product_text', 'normalize', '商品名と説明文を正規化', 780, 80, {
          rules: [
            { column: 'product_name', operation: 'trim' },
            { column: 'product_name', operation: 'normalize_spaces' },
            { column: 'maker_name', operation: 'trim' },
            { column: 'brand_name', operation: 'trim' },
            { column: 'product_description', operation: 'normalize_spaces' },
            { column: 'search_keywords', operation: 'normalize_spaces' },
          ],
        }),
        node('normalize_product_commerce', 'normalize', '価格とEC掲載区分を正規化', 1020, 80, {
          rules: [
            { column: 'list_price', operation: 'round', precision: 0 },
            { column: 'pack_count', operation: 'round', precision: 0 },
            { column: 'tax_type', operation: 'trim' },
            { column: 'temperature_zone', operation: 'trim' },
            { column: 'ec_listing_flag', operation: 'trim' },
          ],
        }),
        node('clean_product_master', 'clean', '商品マスターの欠損補正', 1260, 80, {
          rules: [
            { operation: 'drop_null_rows', columns: ['jan_code', 'product_name', 'category_id'] },
            { operation: 'fill_null', column: 'search_keywords', value: '要キーワード確認' },
            { operation: 'fill_null', column: 'product_description', value: '要説明追記' },
            { operation: 'clamp', column: 'list_price', min: 1 },
            { operation: 'clamp', column: 'pack_count', min: 1 },
          ],
        }),

        retailJSONInputNode('input_category_master', 'ECカテゴリーマスター', 60, 330, files.categoryMaster.publicId, [
          { column: 'category_id', path: 'category_id' },
          { column: 'ec_large_category', path: 'ec_large_category' },
          { column: 'ec_middle_category', path: 'ec_middle_category' },
          { column: 'ec_small_category', path: 'ec_small_category' },
          { column: 'required_attributes', path: 'required_attributes' },
          { column: 'required_description_items', path: 'required_description_items' },
          { column: 'category_priority', path: 'category_priority' },
          { column: 'marketplace_hint', path: 'marketplace_hint' },
        ]),
        node('normalize_category_keys', 'normalize', 'カテゴリキーを正規化', 300, 330, {
          rules: [
            { column: 'category_id', operation: 'trim' },
            { column: 'category_id', operation: 'uppercase' },
            { column: 'ec_large_category', operation: 'normalize_spaces' },
            { column: 'ec_middle_category', operation: 'normalize_spaces' },
            { column: 'ec_small_category', operation: 'normalize_spaces' },
            { column: 'category_priority', operation: 'round', precision: 0 },
          ],
        }),
        node('clean_category_master', 'clean', 'カテゴリーマスターの欠損補正', 540, 330, {
          rules: [
            { operation: 'drop_null_rows', columns: ['category_id', 'ec_large_category', 'ec_middle_category', 'ec_small_category'] },
            { operation: 'fill_null', column: 'required_attributes', value: '要属性定義' },
            { operation: 'fill_null', column: 'required_description_items', value: '要説明項目定義' },
            { operation: 'clamp', column: 'category_priority', min: 1, max: 100 },
          ],
        }),

        node('join_product_category', 'join', '商品情報とECカテゴリを結合', 1500, 180, {
          joinType: 'left',
          joinStrictness: 'any',
          leftKeys: ['category_id'],
          rightKeys: ['category_id'],
          selectColumns: ['ec_large_category', 'ec_middle_category', 'ec_small_category', 'required_attributes', 'required_description_items', 'category_priority', 'marketplace_hint'],
        }),

        retailJSONInputNode('input_ec_performance', 'EC販売・検索・返品実績', 1020, 520, files.performance.publicId, [
          { column: 'jan_code', path: 'jan_code' },
          { column: 'product_page_views_30d', path: 'product_page_views_30d' },
          { column: 'search_visits_30d', path: 'search_visits_30d' },
          { column: 'add_to_cart_30d', path: 'add_to_cart_30d' },
          { column: 'purchases_30d', path: 'purchases_30d' },
          { column: 'returns_30d', path: 'returns_30d' },
          { column: 'no_result_searches_30d', path: 'no_result_searches_30d' },
          { column: 'top_search_term', path: 'top_search_term' },
          { column: 'average_review', path: 'average_review' },
          { column: 'stockout_days_30d', path: 'stockout_days_30d' },
          { column: 'conversion_rate', path: 'conversion_rate' },
          { column: 'return_rate', path: 'return_rate' },
          { column: 'search_gap_rate', path: 'search_gap_rate' },
        ]),
        node('normalize_performance_metrics', 'normalize', 'EC実績指標を正規化', 1260, 520, {
          rules: [
            { column: 'jan_code', operation: 'trim' },
            { column: 'jan_code', operation: 'remove_symbols' },
            { column: 'product_page_views_30d', operation: 'round', precision: 0 },
            { column: 'search_visits_30d', operation: 'round', precision: 0 },
            { column: 'add_to_cart_30d', operation: 'round', precision: 0 },
            { column: 'purchases_30d', operation: 'round', precision: 0 },
            { column: 'returns_30d', operation: 'round', precision: 0 },
            { column: 'no_result_searches_30d', operation: 'round', precision: 0 },
            { column: 'average_review', operation: 'round', precision: 1 },
            { column: 'stockout_days_30d', operation: 'round', precision: 0 },
            { column: 'conversion_rate', operation: 'round', precision: 4 },
            { column: 'return_rate', operation: 'round', precision: 4 },
            { column: 'search_gap_rate', operation: 'round', precision: 4 },
          ],
        }),
        node('clean_performance_metrics', 'clean', 'EC実績の欠損補正', 1500, 520, {
          rules: [
            { operation: 'drop_null_rows', columns: ['jan_code'] },
            { operation: 'fill_null', column: 'top_search_term', value: '検索語なし' },
            { operation: 'clamp', column: 'conversion_rate', min: 0, max: 1 },
            { operation: 'clamp', column: 'return_rate', min: 0, max: 1 },
            { operation: 'clamp', column: 'search_gap_rate', min: 0, max: 1 },
          ],
        }),

        node('join_product_performance', 'join', '商品情報とEC実績を結合', 1740, 300, {
          joinType: 'left',
          joinStrictness: 'any',
          leftKeys: ['jan_code'],
          rightKeys: ['jan_code'],
          selectColumns: [
            'product_page_views_30d',
            'search_visits_30d',
            'add_to_cart_30d',
            'purchases_30d',
            'returns_30d',
            'no_result_searches_30d',
            'top_search_term',
            'average_review',
            'stockout_days_30d',
            'conversion_rate',
            'return_rate',
            'search_gap_rate',
          ],
        }),
        node('complete_catalog_recommendations', 'schema_completion', '改善アクションを補完', 1980, 300, {
          rules: [
            { targetColumn: 'listing_improvement_action', method: 'literal', value: '説明文・属性・検索キーワードを優先確認' },
            { targetColumn: 'md_review_reason', method: 'literal', value: 'カテゴリ整合性と実績指標をMDが確認' },
            { targetColumn: 'catalog_quality_score', method: 'literal', value: '82' },
            { targetColumn: 'category_review_flag', method: 'literal', value: '要確認' },
          ],
        }),
        node('validate_product_master_quality', 'validate', '商品マスター品質を検証', 2220, 220, {
          statusColumn: 'product_master_quality_status',
          errorsColumn: 'product_master_quality_errors_json',
          rules: [
            { column: 'jan_code', operator: 'required', severity: 'error' },
            { column: 'jan_code', operator: 'unique', severity: 'error' },
            { column: 'product_name', operator: 'required', severity: 'error' },
            { column: 'list_price', operator: 'range', min: 1, max: 1000000, severity: 'error' },
            { column: 'product_description', operator: 'required', severity: 'warning' },
          ],
        }),
        node('validate_category_attribute_quality', 'validate', 'ECカテゴリ・属性を検証', 2460, 220, {
          statusColumn: 'category_attribute_status',
          errorsColumn: 'category_attribute_errors_json',
          rules: [
            { column: 'ec_large_category', operator: 'required', severity: 'error' },
            { column: 'ec_middle_category', operator: 'required', severity: 'error' },
            { column: 'ec_small_category', operator: 'required', severity: 'error' },
            { column: 'required_attributes', operator: 'required', severity: 'warning' },
            { column: 'conversion_rate', operator: 'range', min: 0, max: 1, severity: 'error' },
            { column: 'return_rate', operator: 'range', min: 0, max: 1, severity: 'error' },
          ],
        }),
        node('evaluate_catalog_quality_score', 'quality_report', '商品掲載品質を評価', 2700, 220, {
          columns: ['jan_code', 'product_name', 'ec_large_category', 'ec_middle_category', 'ec_small_category', 'product_description', 'search_keywords', 'conversion_rate', 'return_rate', 'search_gap_rate', 'catalog_quality_score'],
        }),
        outputNode(suffix, ['jan_code'], 'output_ec_listing_improvement', 2940, 100, {
          displayName: `EC運用向け商品掲載改善リスト ${suffix}`,
          tableName: `ec_product_listing_improvement_${suffix}`,
          columns: [
            { sourceColumn: 'jan_code' },
            { sourceColumn: 'product_name' },
            { sourceColumn: 'maker_name' },
            { sourceColumn: 'brand_name' },
            { sourceColumn: 'spec_size' },
            { sourceColumn: 'list_price', type: 'number' },
            { sourceColumn: 'ec_large_category' },
            { sourceColumn: 'ec_middle_category' },
            { sourceColumn: 'ec_small_category' },
            { sourceColumn: 'required_attributes' },
            { sourceColumn: 'required_description_items' },
            { sourceColumn: 'search_keywords' },
            { sourceColumn: 'top_search_term' },
            { sourceColumn: 'catalog_quality_score', type: 'number' },
            { sourceColumn: 'listing_improvement_action' },
            { sourceColumn: 'product_master_quality_status' },
            { sourceColumn: 'category_attribute_status' },
            { sourceColumn: 'quality_report_json' },
          ],
        }),
        outputNode(suffix, ['jan_code'], 'output_md_category_review', 2940, 380, {
          displayName: `商品部MD向けカテゴリ見直しレポート ${suffix}`,
          tableName: `md_category_review_report_${suffix}`,
          columns: [
            { sourceColumn: 'jan_code' },
            { sourceColumn: 'product_name' },
            { sourceColumn: 'internal_large_category' },
            { sourceColumn: 'internal_middle_category' },
            { sourceColumn: 'internal_small_category' },
            { sourceColumn: 'ec_large_category' },
            { sourceColumn: 'ec_middle_category' },
            { sourceColumn: 'ec_small_category' },
            { sourceColumn: 'category_review_flag' },
            { sourceColumn: 'product_page_views_30d', type: 'number' },
            { sourceColumn: 'purchases_30d', type: 'number' },
            { sourceColumn: 'conversion_rate', type: 'number' },
            { sourceColumn: 'return_rate', type: 'number' },
            { sourceColumn: 'stockout_days_30d', type: 'number' },
            { sourceColumn: 'marketplace_hint' },
            { sourceColumn: 'md_review_reason' },
          ],
        }),
      ],
      edges: [
        ...linearEdges(['input_product_excel', 'extract_product_excel', 'normalize_product_codes', 'normalize_product_text', 'normalize_product_commerce', 'clean_product_master']),
        ...linearEdges(['input_category_master', 'normalize_category_keys', 'clean_category_master']),
        { id: 'clean_product_master-join_product_category', source: 'clean_product_master', target: 'join_product_category' },
        { id: 'clean_category_master-join_product_category', source: 'clean_category_master', target: 'join_product_category' },
        ...linearEdges(['input_ec_performance', 'normalize_performance_metrics', 'clean_performance_metrics']),
        { id: 'join_product_category-join_product_performance', source: 'join_product_category', target: 'join_product_performance' },
        { id: 'clean_performance_metrics-join_product_performance', source: 'clean_performance_metrics', target: 'join_product_performance' },
        ...linearEdges(['join_product_performance', 'complete_catalog_recommendations', 'validate_product_master_quality', 'validate_category_attribute_quality', 'evaluate_catalog_quality_score']),
        { id: 'evaluate_catalog_quality_score-output_ec_listing_improvement', source: 'evaluate_catalog_quality_score', target: 'output_ec_listing_improvement' },
        { id: 'evaluate_catalog_quality_score-output_md_category_review', source: 'evaluate_catalog_quality_score', target: 'output_md_category_review' },
      ],
    }
  }

  function assertRetailPromoInventoryRun(run) {
    if (run.status !== 'completed') {
      throw new Error(`retail promo inventory run did not complete: ${run.status} ${run.errorSummary ?? ''}`)
    }
    const storeOutput = (run.outputs ?? []).find((item) => item.nodeId === 'output_store_actions')
    const hqOutput = (run.outputs ?? []).find((item) => item.nodeId === 'output_hq_promo_effectiveness')
    if (!storeOutput || storeOutput.status !== 'completed' || storeOutput.rowCount !== retailPromoInventoryRowCount) {
      throw new Error(`unexpected retail store output: ${JSON.stringify(storeOutput)}`)
    }
    if (!hqOutput || hqOutput.status !== 'completed' || hqOutput.rowCount !== retailPromoInventoryRowCount) {
      throw new Error(`unexpected retail HQ output: ${JSON.stringify(hqOutput)}`)
    }
    for (const nodeId of ['join_sales_inventory', 'join_promotion_context', 'validate_source_quality', 'validate_retail_business_rules', 'evaluate_promo_inventory_score']) {
      const step = findStep(run, nodeId)
      if (!step?.metadata?.queryStats?.queryId) {
        throw new Error(`retail step queryStats missing for ${nodeId}: ${JSON.stringify(step)}`)
      }
    }
    if (!findStep(run, 'evaluate_promo_inventory_score')?.metadata?.quality) {
      throw new Error(`retail evaluation quality metadata missing: ${JSON.stringify(findStep(run, 'evaluate_promo_inventory_score'))}`)
    }
  }

  async function runRetailPromoInventoryScenario(workspacePublicId) {
    const files = await uploadRetailPromoInventoryFiles(workspacePublicId)
    const suffix = `retail_promo_inventory_${Date.now()}`
    const pipeline = await jsonRequest('/api/v1/data-pipelines', 'POST', {
      name: `Smoke: 小売販促・在庫パイプライン ${new Date().toISOString()}`,
      description: [
        '日本の小売業シナリオ: POS売上、店舗別在庫、販促カレンダーを結合し、チラシ・エンド陳列・値引き時の欠品と日配品の売れ残りを同時に確認する。',
        '出力は店舗向けの補充・値引きアクションと、本部向けの販促効果確認に分ける。',
      ].join(' '),
    }, { 'Idempotency-Key': crypto.randomUUID() })
    created.pipelinePublicIds.push(pipeline.publicId)
    const version = await createPublishedVersion(pipeline.publicId, retailPromoInventoryGraph(files, suffix))
    const run = await requestRun(version.publicId)
    const completed = await waitForRun(pipeline.publicId, run.publicId, assertRetailPromoInventoryRun)
    return {
      scenario: 'retail_promo_inventory',
      workspacePublicId,
      driveFilePublicIds: {
        posSales: files.posSales.publicId,
        inventory: files.inventory.publicId,
        promotion: files.promotion.publicId,
      },
      pipelinePublicId: pipeline.publicId,
      versionPublicId: version.publicId,
      runPublicId: completed.publicId,
      detailUrl: `${frontendURL}/data-pipelines/${pipeline.publicId}`,
      rowCount: completed.rowCount,
      joins: {
        salesInventory: findStep(completed, 'join_sales_inventory')?.metadata,
        promotionContext: findStep(completed, 'join_promotion_context')?.metadata,
      },
      validations: {
        sourceQuality: findStep(completed, 'validate_source_quality')?.metadata?.validation,
        businessRules: findStep(completed, 'validate_retail_business_rules')?.metadata?.validation,
      },
      evaluation: findStep(completed, 'evaluate_promo_inventory_score')?.metadata?.quality,
      outputs: completed.outputs,
    }
  }

  function assertRetailProductCatalogQualityRun(run) {
    if (run.status !== 'completed') {
      throw new Error(`retail product catalog quality run did not complete: ${run.status} ${run.errorSummary ?? ''}`)
    }
    const listingOutput = (run.outputs ?? []).find((item) => item.nodeId === 'output_ec_listing_improvement')
    const mdOutput = (run.outputs ?? []).find((item) => item.nodeId === 'output_md_category_review')
    if (!listingOutput || listingOutput.status !== 'completed' || listingOutput.rowCount !== retailProductCatalogQualityRowCount) {
      throw new Error(`unexpected EC listing improvement output: ${JSON.stringify(listingOutput)}`)
    }
    if (!mdOutput || mdOutput.status !== 'completed' || mdOutput.rowCount !== retailProductCatalogQualityRowCount) {
      throw new Error(`unexpected MD category review output: ${JSON.stringify(mdOutput)}`)
    }
    for (const nodeId of ['join_product_category', 'join_product_performance', 'validate_product_master_quality', 'validate_category_attribute_quality', 'evaluate_catalog_quality_score']) {
      const step = findStep(run, nodeId)
      if (!step?.metadata?.queryStats?.queryId) {
        throw new Error(`catalog quality step queryStats missing for ${nodeId}: ${JSON.stringify(step)}`)
      }
    }
    if (!findStep(run, 'evaluate_catalog_quality_score')?.metadata?.quality) {
      throw new Error(`catalog quality evaluation metadata missing: ${JSON.stringify(findStep(run, 'evaluate_catalog_quality_score'))}`)
    }
  }

  async function runRetailProductCatalogQualityScenario(workspacePublicId) {
    const files = await uploadRetailProductCatalogQualityFiles(workspacePublicId)
    const suffix = `retail_product_catalog_quality_${Date.now()}`
    const pipeline = await jsonRequest('/api/v1/data-pipelines', 'POST', {
      name: `Smoke: 商品神エクセルECカテゴリ整備 ${new Date().toISOString()}`,
      description: [
        '日本の小売業シナリオ: 商品登録依頼の神エクセル、楽天/Amazon風のECカテゴリーマスター、EC販売・検索・返品実績を結合する。',
        'EC運用向けの商品掲載改善リストと、商品部MD向けのカテゴリ見直しレポートを分けて出力する。',
      ].join(' '),
    }, { 'Idempotency-Key': crypto.randomUUID() })
    created.pipelinePublicIds.push(pipeline.publicId)
    const version = await createPublishedVersion(pipeline.publicId, retailProductCatalogQualityGraph(files, suffix))
    const run = await requestRun(version.publicId)
    const completed = await waitForRun(pipeline.publicId, run.publicId, assertRetailProductCatalogQualityRun)
    return {
      scenario: 'retail_product_catalog_quality',
      workspacePublicId,
      driveFilePublicIds: {
        productExcel: files.productExcel.publicId,
        categoryMaster: files.categoryMaster.publicId,
        performance: files.performance.publicId,
      },
      pipelinePublicId: pipeline.publicId,
      versionPublicId: version.publicId,
      runPublicId: completed.publicId,
      detailUrl: `${frontendURL}/data-pipelines/${pipeline.publicId}`,
      rowCount: completed.rowCount,
      joins: {
        productCategory: findStep(completed, 'join_product_category')?.metadata,
        productPerformance: findStep(completed, 'join_product_performance')?.metadata,
      },
      validations: {
        productMasterQuality: findStep(completed, 'validate_product_master_quality')?.metadata?.validation,
        categoryAttributeQuality: findStep(completed, 'validate_category_attribute_quality')?.metadata?.validation,
      },
      evaluation: findStep(completed, 'evaluate_catalog_quality_score')?.metadata?.quality,
      outputs: completed.outputs,
    }
  }

  return {
    runRetailPromoInventoryScenario,
    runRetailProductCatalogQualityScenario,
  }
}
