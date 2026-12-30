package i18n

func init() {
	for key, labels := range map[string][3]string{
		"roles":         {"Hits with a starter: %d/%d · With an extender: %d/%d · No line found: %d", "初動札ありの成功：%d/%d · 展開補助札あり：%d/%d · 展開なし：%d", "有初动时成功：%d/%d · 有补点时成功：%d/%d · 未找到路线：%d"},
		"retained":      {"Still found a line against the hand trap: %d/%d successful passive hands", "誘発なしで成功した手札のうち、誘発ありでも成功：%d/%d", "无干扰时成功的手牌中，面对手坑仍可展开：%d/%d"},
		"title":         {"Combo Solver", "展開探索", "展开求解"},
		"hint":          {"Search turn 1 from the original deal. Choose a goal, an optional hand trap and any required face-up cards. Scores and interruptions are estimates.", "最初の手札から先攻1ターン目を探索。目標、相手の手札誘発、必要な表側表示カードを指定できます。点数と妨害数は推定値です。", "从初始手牌搜索先攻第一回合。可选择目标、对方手坑和场上必须表侧表示的卡。分数及干扰数为估算值。"},
		"board":         {"Best board", "盤面重視", "最优场面"},
		"interruptions": {"Most interruptions", "妨害数重視", "最多干扰"},
		"resources":     {"Keep cards in hand", "手札重視", "保留手牌"},
		"shortest":      {"Fewest decisions", "最短手順", "最少步骤"},
		"win":           {"Turn 1 win", "先攻ワンキル", "先攻第一回合获胜"},
		"pass":          {"Opponent passes", "相手はパス", "对方不响应"},
		"target":        {"Required face-up card (optional)", "必要な表側表示カード（任意）", "指定表侧表示的卡（可选）"},
		"add":           {"+ Require another", "＋ 条件を追加", "＋ 添加条件"},
		"deep":          {"Deep search", "詳細探索", "深度搜索"},
		"sample":        {"Sample 10 hands", "手札10回を検証", "抽样 10 手牌"},
		"cancel":        {"Searching… Cancel", "探索中… 中止", "搜索中… 取消"},
		"run":           {"Find combos", "探索する", "开始搜索"},
		"stats":         {"%d simulations · %d merged · %d rejected · %.1f s total", "シミュレーション %d 回 · 統合 %d · 除外 %d · 計 %.1f 秒", "%d 次模拟 · 合并 %d · 排除 %d · 共 %.1f 秒"},
		"limited":       {"Search limit reached", "探索上限に到達", "已达到搜索上限"},
		"opening":       {"Opening hand: %s", "初手：%s", "起手：%s"},
		"compare":       {"Against %s at the first opportunity · Best score without it: %s", "最初の機会に %s を使用 · 誘発なしの最高点：%s", "对方在首次可用时发动 %s · 无干扰最高分：%s"},
		"hits":          {"Quick sample: %d/%d hands found a line · Mean score for hits: %.1f", "簡易検証：%d/%d 回で展開発見 · 成功時の平均点 %.1f", "快速抽样：%d/%d 手牌找到路线 · 成功时平均分 %.1f"},
		"empty":         {"No qualifying line found within this search. Try another goal or opening hand.", "条件を満たす展開が見つかりません。目標または初手を変更してください。", "本次搜索未找到符合条件的路线。请尝试其他目标或起手。"},
		"line":          {"%d decisions · %d cards left in hand · %d potential interruptions", "%d 手 · 残り手札 %d 枚 · 推定妨害数 %d", "%d 步 · 剩余 %d 张手牌 · 预计 %d 次干扰"},
		"unused":        {"Trap unused", "誘発未使用", "未发动手坑"},
		"boardnames":    {"Field: %s", "盤面：%s", "场上：%s"},
		"practice":      {"▶ replaces the current practice position with that decision. ↳ switches branches.", "▶ で練習中の盤面をその手順の直前に戻します。↳ で分岐を切り替えます。", "▶ 将当前练习局面替换为该步骤之前的状态，↳ 切换路线。"},
		"opp":           {"Opponent", "相手", "对方"},
		"stop":          {"Stop here", "ここで終了", "在此结束"},
		"step.summon":   {"Summon", "召喚", "召唤"},
		"step.spsummon": {"Special Summon", "特殊召喚", "特殊召唤"},
		"step.activate": {"Activate", "発動", "发动"},
		"step.position": {"Change position", "表示形式変更", "改变表示形式"},
		"step.set":      {"Set", "セット", "盖放"},
		"step.yes":      {"Yes", "はい", "是"},
		"step.no":       {"No", "いいえ", "否"},
		"step.select":   {"Select", "選択", "选择"},
		"step.option":   {"Choose", "選択肢", "选择效果"},
		"step.skip":     {"Skip", "スキップ", "跳过"},
		"step.finish":   {"Finish selection", "選択完了", "确认选择"},
		"step.pass":     {"Pass", "パス", "不响应"},
	} {
		for i, locale := range []string{LocaleEN, LocaleJA, LocaleZH} {
			catalog[locale]["solver."+key] = labels[i]
		}
	}
}
