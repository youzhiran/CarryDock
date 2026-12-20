package pinyin

import (
	"strings"
	"testing"
)

func TestMatchesPinyinInitials(t *testing.T) {
	cases := []struct {
		text  string
		query string
		want  bool
	}{
		// 常见简体软件名
		{"微信", "wx", true},
		{"微信", "WX", true},
		{"腾讯会议", "txhy", true},
		{"腾讯会议", "hy", true},
		{"图吧工具箱", "tbgjx", true},
		{"图吧工具箱", "gjx", true},
		{"图吧工具箱", "tb gjx", true},
		{"剪映", "jy", true},
		{"夸克网盘", "kkwp", true},
		{"搜狗输入法", "sgsrf", true},
		{"火绒安全", "hraq", true},

		// GB2312 二级字及扩展汉字
		{"哔哩哔哩", "blbl", true},
		{"福昕阅读器", "fxydq", true},
		{"喵呜工具", "mwgj", true},
		{"睿频监视器", "rpjsq", true},

		// 繁体中文
		{"電腦軟件", "dnrj", true},
		{"瀏覽器", "llq", true},
		{"系統設定", "xtsd", true},
		{"開發模式", "kfms", true},

		// 多音字（不同首字母均应命中）
		{"网易云音乐", "wyyyy", true},
		{"网易云音乐", "wyyyl", true},
		{"快乐星球", "klxq", true},
		{"命令行工具", "mlhgj", true},
		{"命令行工具", "mlxgj", true},
		{"重装系统", "czxt", true},
		{"重装系统", "zzxt", true},
		{"调试工具", "tsgj", true},
		{"调试工具", "dsgj", true},
		{"长截图", "cjt", true},
		{"长截图", "zjt", true},
		{"银行助手", "yhzs", true},
		{"弹幕助手", "dmzs", true},
		{"弹幕助手", "tmzs", true},

		// 中英数混排与符号忽略
		{"QQ音乐", "qqyy", true},
		{"QQ 音乐", "qqyy", true},
		{"360安全卫士", "360aqws", true},
		{"CPU-Z 中文版", "cpuzzwb", true},
		{"CPU-Z 中文版", "zwb", true},
		{"图吧工具箱 2026", "tbgjx2026", true},

		// 中文 + 拼音首字母混合查询
		{"图吧工具箱", "图吧gjx", true},
		{"微信", "微x", true},

		// 负例：防误匹配
		{"微星", "微信", false},
		{"微信", "wxx", false},
		{"微信", "abc", false},
		{"微信", "--wx", false},
		{"图吧工具箱", "tgx", false},
		{"Alpha", "alx", false},
	}

	for _, tc := range cases {
		got := Matches(tc.text, strings.ToLower(strings.TrimSpace(tc.query)))
		if got != tc.want {
			t.Errorf("Matches(%q, %q) = %v, want %v", tc.text, tc.query, got, tc.want)
		}
	}
}
