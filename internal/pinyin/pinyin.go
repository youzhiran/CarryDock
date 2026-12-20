package pinyin

import (
	"strings"
	"unicode"
)

// polyphoneInitials 补充常见多音字（含简繁体）的不同首字母读音，避免如“音乐(yy)/快乐(kl)”“命令行(mlh)/运行(yx)”等漏检。
var polyphoneInitials = map[rune]string{
	'乐': "ly", '樂': "ly",
	'重': "zc",
	'长': "cz", '長': "cz",
	'行': "xh",
	'调': "dt", '調': "dt",
	'校': "xj",
	'传': "cz", '傳': "cz",
	'解': "jx",
	'卡': "kq",
	'单': "dsc", '單': "dsc",
	'会': "hk", '會': "hk",
	'奇': "qj",
	'系': "xj", '係': "xj",
	'降': "jx",
	'弹': "td", '彈': "td",
	'提': "td",
	'藏': "cz",
	'曾': "cz",
	'省': "sx",
	'盛': "sc",
	'率': "ls",
	'秘': "mb",
	'屏': "pb",
	'区': "qo", '區': "qo",
	'识': "sz", '識': "sz",
	'宿': "sx",
	'折': "zs",
	'朝': "cz",
	'壳': "kq", '殼': "kq",
	'炮': "pb",
	'厦': "sx", '廈': "sx",
	'石': "sd",
	'纤': "xq", '纖': "xq",
	'粘': "zn",
	'便': "bp",
	'查': "cz",
	'给': "gj", '給': "gj",
	'参': "cs", '參': "cs",
	'恶': "ew", '惡': "ew",
	'番': "fp",
	'否': "fp",
	'颈': "jg", '頸': "jg",
	'谷': "gy",
	'龟': "gjq", '龜': "gjq",
	'柜': "gj", '櫃': "gj",
	'吓': "xh", '嚇': "xh",
	'虹': "hj",
	'贾': "jg", '賈': "jg",
	'见': "jx", '見': "jx",
	'强': "qj",
	'靓': "lj", '靚': "lj",
	'弄': "nl",
	'刨': "pb",
	'瀑': "pb",
	'期': "qj",
	'栖': "qx", '棲': "qx",
	'齐': "qj", '齊': "qj",
	'稽': "jq",
	'伺': "cs",
	'汤': "ts", '湯': "ts",
	'尾': "wy",
	'蔚': "wy",
	'轧': "zyg", '軋': "zyg",
	'幢': "zc",
	'圈': "qj",
	'仇': "cq",
	'畜': "cx",
	'泊': "bp",
	'蔓': "mw",
	'巷': "xh",
	'乘': "cs",
	'呵': "ha",
	'嗯': "ne",
	'喔': "ow",
	'吖': "ya",
	'腌': "ya",
}

// hanziInitialMask 返回单个汉字所有可能拼音首字母的位掩码（bit 0..25 对应 'a'..'z'）；非汉字或无映射返回 0。
func hanziInitialMask(r rune) uint32 {
	if r < hanziTableMin || r > hanziTableMax {
		return 0
	}
	var mask uint32
	if b := hanziInitialTable[r-hanziTableMin]; b >= 'a' && b <= 'z' {
		mask |= 1 << (b - 'a')
	}
	if extra, ok := polyphoneInitials[r]; ok {
		for i := 0; i < len(extra); i++ {
			b := extra[i]
			if b >= 'a' && b <= 'z' {
				mask |= 1 << (b - 'a')
			}
		}
	}
	return mask
}

type token struct {
	raw         rune
	initialMask uint32
}

// Matches 判断 text 是否匹配已转小写并去除首尾空白的搜索词 lowerQuery。
// 优先进行常规不区分大小写子串匹配；若未命中且 text 包含汉字，则进一步尝试拼音首字母连续子串匹配。
func Matches(text, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	if text == "" {
		return false
	}
	if strings.Contains(strings.ToLower(text), lowerQuery) {
		return true
	}
	return MatchInitials(text, lowerQuery)
}

// MatchInitials 对含汉字的文本执行拼音首字母（支持中英混排与多音字）连续子串匹配。
// lowerQuery 需已转为小写并去除首尾空白。
func MatchInitials(text, lowerQuery string) bool {
	if text == "" || lowerQuery == "" {
		return false
	}

	var qBuf [32]rune
	qTokens := qBuf[:0]
	hasASCIILetter := false
	for _, r := range lowerQuery {
		switch {
		case r >= 'a' && r <= 'z':
			hasASCIILetter = true
			qTokens = append(qTokens, r)
		case r >= '0' && r <= '9':
			qTokens = append(qTokens, r)
		case r >= hanziTableMin && r <= hanziTableMax:
			qTokens = append(qTokens, r)
		case unicode.IsSpace(r):
			continue
		default:
			// 包含符号（如 "--dev"、".exe"）时只走常规子串匹配，避免误匹配
			return false
		}
	}
	if !hasASCIILetter || len(qTokens) == 0 {
		return false
	}

	var tBuf [64]token
	tTokens := tBuf[:0]
	hasHanzi := false
	for _, r := range text {
		switch {
		case r >= 'A' && r <= 'Z':
			tTokens = append(tTokens, token{raw: r + ('a' - 'A')})
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			tTokens = append(tTokens, token{raw: r})
		case r >= hanziTableMin && r <= hanziTableMax:
			hasHanzi = true
			tTokens = append(tTokens, token{
				raw:         r,
				initialMask: hanziInitialMask(r),
			})
		}
	}
	if !hasHanzi || len(qTokens) > len(tTokens) {
		return false
	}

	limit := len(tTokens) - len(qTokens)
	for i := 0; i <= limit; i++ {
		matched := true
		for j, qr := range qTokens {
			tt := tTokens[i+j]
			if qr >= 'a' && qr <= 'z' {
				bit := uint32(1) << (qr - 'a')
				if tt.raw != qr && tt.initialMask&bit == 0 {
					matched = false
					break
				}
			} else if tt.raw != qr {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}
