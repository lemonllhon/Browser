package backend

import (
	"strings"

	"trace-browser/backend/internal/browser"
)

type fingerprintArg struct {
	raw string
	key string
	val string
}

func parseFingerprintArgs(args []string) []fingerprintArg {
	out := make([]fingerprintArg, 0, len(args))
	for _, raw := range args {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		equal := strings.Index(raw, "=")
		if equal < 0 {
			out = append(out, fingerprintArg{raw: raw, key: raw})
			continue
		}
		out = append(out, fingerprintArg{raw: raw, key: raw[:equal], val: raw[equal+1:]})
	}
	return out
}

type localePreset struct {
	code      string
	lang      string
	timezones []string
}

var localePresets = map[string]localePreset{
	"CN": {code: "CN", lang: "zh-CN", timezones: []string{"Asia/Shanghai"}},
	"US": {code: "US", lang: "en-US", timezones: []string{"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Phoenix", "America/Anchorage", "Pacific/Honolulu"}},
	"JP": {code: "JP", lang: "ja-JP", timezones: []string{"Asia/Tokyo"}},
	"AU": {code: "AU", lang: "en-AU", timezones: []string{"Australia/Sydney", "Australia/Melbourne", "Australia/Brisbane", "Australia/Perth", "Australia/Adelaide", "Australia/Darwin"}},
	"SG": {code: "SG", lang: "en-SG", timezones: []string{"Asia/Singapore"}},
	"GB": {code: "GB", lang: "en-GB", timezones: []string{"Europe/London"}},
	"CA": {code: "CA", lang: "en-CA", timezones: []string{"America/Toronto", "America/Vancouver", "America/Winnipeg", "America/Edmonton", "America/Halifax", "America/St_Johns"}},
	"KR": {code: "KR", lang: "ko-KR", timezones: []string{"Asia/Seoul"}},
	"DE": {code: "DE", lang: "de-DE", timezones: []string{"Europe/Berlin"}},
	"FR": {code: "FR", lang: "fr-FR", timezones: []string{"Europe/Paris"}},
	"IT": {code: "IT", lang: "it-IT", timezones: []string{"Europe/Rome"}},
	"ES": {code: "ES", lang: "es-ES", timezones: []string{"Europe/Madrid"}},
	"NL": {code: "NL", lang: "nl-NL", timezones: []string{"Europe/Amsterdam"}},
	"SE": {code: "SE", lang: "sv-SE", timezones: []string{"Europe/Stockholm"}},
	"NO": {code: "NO", lang: "nb-NO", timezones: []string{"Europe/Oslo"}},
	"DK": {code: "DK", lang: "da-DK", timezones: []string{"Europe/Copenhagen"}},
	"FI": {code: "FI", lang: "fi-FI", timezones: []string{"Europe/Helsinki"}},
	"RU": {code: "RU", lang: "ru-RU", timezones: []string{"Europe/Moscow", "Asia/Yekaterinburg", "Asia/Novosibirsk", "Asia/Krasnoyarsk", "Asia/Irkutsk", "Asia/Vladivostok", "Asia/Kamchatka"}},
	"IN": {code: "IN", lang: "hi-IN", timezones: []string{"Asia/Kolkata"}},
	"ID": {code: "ID", lang: "id-ID", timezones: []string{"Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura"}},
	"MY": {code: "MY", lang: "ms-MY", timezones: []string{"Asia/Kuala_Lumpur"}},
	"TH": {code: "TH", lang: "th-TH", timezones: []string{"Asia/Bangkok"}},
	"VN": {code: "VN", lang: "vi-VN", timezones: []string{"Asia/Ho_Chi_Minh"}},
	"PH": {code: "PH", lang: "en-PH", timezones: []string{"Asia/Manila"}},
	"NZ": {code: "NZ", lang: "en-NZ", timezones: []string{"Pacific/Auckland", "Pacific/Chatham"}},
	"BR": {code: "BR", lang: "pt-BR", timezones: []string{"America/Sao_Paulo", "America/Manaus", "America/Fortaleza", "America/Recife", "America/Cuiaba"}},
	"MX": {code: "MX", lang: "es-MX", timezones: []string{"America/Mexico_City", "America/Tijuana", "America/Monterrey", "America/Mazatlan"}},
	"AR": {code: "AR", lang: "es-AR", timezones: []string{"America/Argentina/Buenos_Aires"}},
	"CL": {code: "CL", lang: "es-CL", timezones: []string{"America/Santiago"}},
	"CO": {code: "CO", lang: "es-CO", timezones: []string{"America/Bogota"}},
	"PE": {code: "PE", lang: "es-PE", timezones: []string{"America/Lima"}},
	"ZA": {code: "ZA", lang: "en-ZA", timezones: []string{"Africa/Johannesburg"}},
	"EG": {code: "EG", lang: "ar-EG", timezones: []string{"Africa/Cairo"}},
	"AE": {code: "AE", lang: "ar-AE", timezones: []string{"Asia/Dubai"}},
	"SA": {code: "SA", lang: "ar-SA", timezones: []string{"Asia/Riyadh"}},
	"TR": {code: "TR", lang: "tr-TR", timezones: []string{"Europe/Istanbul"}},
	"IL": {code: "IL", lang: "he-IL", timezones: []string{"Asia/Jerusalem"}},
	"HK": {code: "HK", lang: "zh-HK", timezones: []string{"Asia/Hong_Kong"}},
	"MO": {code: "MO", lang: "zh-MO", timezones: []string{"Asia/Macau"}},
	"TW": {code: "TW", lang: "zh-TW", timezones: []string{"Asia/Taipei"}},
	"AF": {code: "AF", lang: "fa-AF", timezones: []string{"Asia/Kabul"}},
	"AL": {code: "AL", lang: "sq-AL", timezones: []string{"Europe/Tirane"}},
	"DZ": {code: "DZ", lang: "ar-DZ", timezones: []string{"Africa/Algiers"}},
	"AD": {code: "AD", lang: "ca-AD", timezones: []string{"Europe/Andorra"}},
	"AO": {code: "AO", lang: "pt-AO", timezones: []string{"Africa/Luanda"}},
	"AG": {code: "AG", lang: "en-AG", timezones: []string{"America/Antigua"}},
	"AM": {code: "AM", lang: "hy-AM", timezones: []string{"Asia/Yerevan"}},
	"AT": {code: "AT", lang: "de-AT", timezones: []string{"Europe/Vienna"}},
	"AZ": {code: "AZ", lang: "az-AZ", timezones: []string{"Asia/Baku"}},
	"BS": {code: "BS", lang: "en-BS", timezones: []string{"America/Nassau"}},
	"BH": {code: "BH", lang: "ar-BH", timezones: []string{"Asia/Bahrain"}},
	"BD": {code: "BD", lang: "bn-BD", timezones: []string{"Asia/Dhaka"}},
	"BB": {code: "BB", lang: "en-BB", timezones: []string{"America/Barbados"}},
	"BY": {code: "BY", lang: "be-BY", timezones: []string{"Europe/Minsk"}},
	"BE": {code: "BE", lang: "nl-BE", timezones: []string{"Europe/Brussels"}},
	"BZ": {code: "BZ", lang: "en-BZ", timezones: []string{"America/Belize"}},
	"BJ": {code: "BJ", lang: "fr-BJ", timezones: []string{"Africa/Porto-Novo"}},
	"BT": {code: "BT", lang: "dz-BT", timezones: []string{"Asia/Thimphu"}},
	"BO": {code: "BO", lang: "es-BO", timezones: []string{"America/La_Paz"}},
	"BA": {code: "BA", lang: "bs-BA", timezones: []string{"Europe/Sarajevo"}},
	"BW": {code: "BW", lang: "en-BW", timezones: []string{"Africa/Gaborone"}},
	"BN": {code: "BN", lang: "ms-BN", timezones: []string{"Asia/Brunei"}},
	"BG": {code: "BG", lang: "bg-BG", timezones: []string{"Europe/Sofia"}},
	"BF": {code: "BF", lang: "fr-BF", timezones: []string{"Africa/Ouagadougou"}},
	"BI": {code: "BI", lang: "fr-BI", timezones: []string{"Africa/Bujumbura"}},
	"KH": {code: "KH", lang: "km-KH", timezones: []string{"Asia/Phnom_Penh"}},
	"CM": {code: "CM", lang: "fr-CM", timezones: []string{"Africa/Douala"}},
	"CV": {code: "CV", lang: "pt-CV", timezones: []string{"Atlantic/Cape_Verde"}},
	"CF": {code: "CF", lang: "fr-CF", timezones: []string{"Africa/Bangui"}},
	"TD": {code: "TD", lang: "fr-TD", timezones: []string{"Africa/Ndjamena"}},
	"KM": {code: "KM", lang: "ar-KM", timezones: []string{"Indian/Comoro"}},
	"CG": {code: "CG", lang: "fr-CG", timezones: []string{"Africa/Brazzaville"}},
	"CD": {code: "CD", lang: "fr-CD", timezones: []string{"Africa/Kinshasa"}},
	"CR": {code: "CR", lang: "es-CR", timezones: []string{"America/Costa_Rica"}},
	"CI": {code: "CI", lang: "fr-CI", timezones: []string{"Africa/Abidjan"}},
	"HR": {code: "HR", lang: "hr-HR", timezones: []string{"Europe/Zagreb"}},
	"CU": {code: "CU", lang: "es-CU", timezones: []string{"America/Havana"}},
	"CY": {code: "CY", lang: "el-CY", timezones: []string{"Asia/Nicosia"}},
	"CZ": {code: "CZ", lang: "cs-CZ", timezones: []string{"Europe/Prague"}},
	"DJ": {code: "DJ", lang: "fr-DJ", timezones: []string{"Africa/Djibouti"}},
	"DM": {code: "DM", lang: "en-DM", timezones: []string{"America/Dominica"}},
	"DO": {code: "DO", lang: "es-DO", timezones: []string{"America/Santo_Domingo"}},
	"EC": {code: "EC", lang: "es-EC", timezones: []string{"America/Guayaquil"}},
	"SV": {code: "SV", lang: "es-SV", timezones: []string{"America/El_Salvador"}},
	"GQ": {code: "GQ", lang: "es-GQ", timezones: []string{"Africa/Malabo"}},
	"ER": {code: "ER", lang: "ti-ER", timezones: []string{"Africa/Asmara"}},
	"EE": {code: "EE", lang: "et-EE", timezones: []string{"Europe/Tallinn"}},
	"SZ": {code: "SZ", lang: "en-SZ", timezones: []string{"Africa/Mbabane"}},
	"ET": {code: "ET", lang: "am-ET", timezones: []string{"Africa/Addis_Ababa"}},
	"FJ": {code: "FJ", lang: "en-FJ", timezones: []string{"Pacific/Fiji"}},
	"GA": {code: "GA", lang: "fr-GA", timezones: []string{"Africa/Libreville"}},
	"GM": {code: "GM", lang: "en-GM", timezones: []string{"Africa/Banjul"}},
	"GE": {code: "GE", lang: "ka-GE", timezones: []string{"Asia/Tbilisi"}},
	"GH": {code: "GH", lang: "en-GH", timezones: []string{"Africa/Accra"}},
	"GR": {code: "GR", lang: "el-GR", timezones: []string{"Europe/Athens"}},
	"GD": {code: "GD", lang: "en-GD", timezones: []string{"America/Grenada"}},
	"GT": {code: "GT", lang: "es-GT", timezones: []string{"America/Guatemala"}},
	"GN": {code: "GN", lang: "fr-GN", timezones: []string{"Africa/Conakry"}},
	"GW": {code: "GW", lang: "pt-GW", timezones: []string{"Africa/Bissau"}},
	"GY": {code: "GY", lang: "en-GY", timezones: []string{"America/Guyana"}},
	"HT": {code: "HT", lang: "fr-HT", timezones: []string{"America/Port-au-Prince"}},
	"HN": {code: "HN", lang: "es-HN", timezones: []string{"America/Tegucigalpa"}},
	"HU": {code: "HU", lang: "hu-HU", timezones: []string{"Europe/Budapest"}},
	"IS": {code: "IS", lang: "is-IS", timezones: []string{"Atlantic/Reykjavik"}},
	"IR": {code: "IR", lang: "fa-IR", timezones: []string{"Asia/Tehran"}},
	"IQ": {code: "IQ", lang: "ar-IQ", timezones: []string{"Asia/Baghdad"}},
	"IE": {code: "IE", lang: "en-IE", timezones: []string{"Europe/Dublin"}},
	"JM": {code: "JM", lang: "en-JM", timezones: []string{"America/Jamaica"}},
	"JO": {code: "JO", lang: "ar-JO", timezones: []string{"Asia/Amman"}},
	"KZ": {code: "KZ", lang: "kk-KZ", timezones: []string{"Asia/Almaty"}},
	"KE": {code: "KE", lang: "en-KE", timezones: []string{"Africa/Nairobi"}},
	"KI": {code: "KI", lang: "en-KI", timezones: []string{"Pacific/Tarawa"}},
	"KW": {code: "KW", lang: "ar-KW", timezones: []string{"Asia/Kuwait"}},
	"KG": {code: "KG", lang: "ky-KG", timezones: []string{"Asia/Bishkek"}},
	"LA": {code: "LA", lang: "lo-LA", timezones: []string{"Asia/Vientiane"}},
	"LV": {code: "LV", lang: "lv-LV", timezones: []string{"Europe/Riga"}},
	"LB": {code: "LB", lang: "ar-LB", timezones: []string{"Asia/Beirut"}},
	"LS": {code: "LS", lang: "en-LS", timezones: []string{"Africa/Maseru"}},
	"LR": {code: "LR", lang: "en-LR", timezones: []string{"Africa/Monrovia"}},
	"LY": {code: "LY", lang: "ar-LY", timezones: []string{"Africa/Tripoli"}},
	"LI": {code: "LI", lang: "de-LI", timezones: []string{"Europe/Vaduz"}},
	"LT": {code: "LT", lang: "lt-LT", timezones: []string{"Europe/Vilnius"}},
	"LU": {code: "LU", lang: "fr-LU", timezones: []string{"Europe/Luxembourg"}},
	"MG": {code: "MG", lang: "fr-MG", timezones: []string{"Indian/Antananarivo"}},
	"MW": {code: "MW", lang: "en-MW", timezones: []string{"Africa/Blantyre"}},
	"MV": {code: "MV", lang: "dv-MV", timezones: []string{"Indian/Maldives"}},
	"ML": {code: "ML", lang: "fr-ML", timezones: []string{"Africa/Bamako"}},
	"MT": {code: "MT", lang: "mt-MT", timezones: []string{"Europe/Malta"}},
	"MH": {code: "MH", lang: "en-MH", timezones: []string{"Pacific/Majuro"}},
	"MR": {code: "MR", lang: "ar-MR", timezones: []string{"Africa/Nouakchott"}},
	"MU": {code: "MU", lang: "en-MU", timezones: []string{"Indian/Mauritius"}},
	"FM": {code: "FM", lang: "en-FM", timezones: []string{"Pacific/Pohnpei"}},
	"MD": {code: "MD", lang: "ro-MD", timezones: []string{"Europe/Chisinau"}},
	"MC": {code: "MC", lang: "fr-MC", timezones: []string{"Europe/Monaco"}},
	"MN": {code: "MN", lang: "mn-MN", timezones: []string{"Asia/Ulaanbaatar"}},
	"ME": {code: "ME", lang: "sr-ME", timezones: []string{"Europe/Podgorica"}},
	"MA": {code: "MA", lang: "ar-MA", timezones: []string{"Africa/Casablanca"}},
	"MZ": {code: "MZ", lang: "pt-MZ", timezones: []string{"Africa/Maputo"}},
	"MM": {code: "MM", lang: "my-MM", timezones: []string{"Asia/Yangon"}},
	"NA": {code: "NA", lang: "en-NA", timezones: []string{"Africa/Windhoek"}},
	"NR": {code: "NR", lang: "en-NR", timezones: []string{"Pacific/Nauru"}},
	"NP": {code: "NP", lang: "ne-NP", timezones: []string{"Asia/Kathmandu"}},
	"NI": {code: "NI", lang: "es-NI", timezones: []string{"America/Managua"}},
	"NE": {code: "NE", lang: "fr-NE", timezones: []string{"Africa/Niamey"}},
	"NG": {code: "NG", lang: "en-NG", timezones: []string{"Africa/Lagos"}},
	"MK": {code: "MK", lang: "mk-MK", timezones: []string{"Europe/Skopje"}},
	"OM": {code: "OM", lang: "ar-OM", timezones: []string{"Asia/Muscat"}},
	"PK": {code: "PK", lang: "ur-PK", timezones: []string{"Asia/Karachi"}},
	"PW": {code: "PW", lang: "en-PW", timezones: []string{"Pacific/Palau"}},
	"PA": {code: "PA", lang: "es-PA", timezones: []string{"America/Panama"}},
	"PG": {code: "PG", lang: "en-PG", timezones: []string{"Pacific/Port_Moresby"}},
	"PY": {code: "PY", lang: "es-PY", timezones: []string{"America/Asuncion"}},
	"PL": {code: "PL", lang: "pl-PL", timezones: []string{"Europe/Warsaw"}},
	"PT": {code: "PT", lang: "pt-PT", timezones: []string{"Europe/Lisbon"}},
	"QA": {code: "QA", lang: "ar-QA", timezones: []string{"Asia/Qatar"}},
	"RO": {code: "RO", lang: "ro-RO", timezones: []string{"Europe/Bucharest"}},
	"RW": {code: "RW", lang: "rw-RW", timezones: []string{"Africa/Kigali"}},
	"KN": {code: "KN", lang: "en-KN", timezones: []string{"America/St_Kitts"}},
	"LC": {code: "LC", lang: "en-LC", timezones: []string{"America/St_Lucia"}},
	"VC": {code: "VC", lang: "en-VC", timezones: []string{"America/St_Vincent"}},
	"WS": {code: "WS", lang: "en-WS", timezones: []string{"Pacific/Apia"}},
	"SM": {code: "SM", lang: "it-SM", timezones: []string{"Europe/San_Marino"}},
	"ST": {code: "ST", lang: "pt-ST", timezones: []string{"Africa/Sao_Tome"}},
	"SN": {code: "SN", lang: "fr-SN", timezones: []string{"Africa/Dakar"}},
	"RS": {code: "RS", lang: "sr-RS", timezones: []string{"Europe/Belgrade"}},
	"SC": {code: "SC", lang: "en-SC", timezones: []string{"Indian/Mahe"}},
	"SL": {code: "SL", lang: "en-SL", timezones: []string{"Africa/Freetown"}},
	"SK": {code: "SK", lang: "sk-SK", timezones: []string{"Europe/Bratislava"}},
	"SI": {code: "SI", lang: "sl-SI", timezones: []string{"Europe/Ljubljana"}},
	"SB": {code: "SB", lang: "en-SB", timezones: []string{"Pacific/Guadalcanal"}},
	"SO": {code: "SO", lang: "so-SO", timezones: []string{"Africa/Mogadishu"}},
	"SS": {code: "SS", lang: "en-SS", timezones: []string{"Africa/Juba"}},
	"LK": {code: "LK", lang: "si-LK", timezones: []string{"Asia/Colombo"}},
	"SD": {code: "SD", lang: "ar-SD", timezones: []string{"Africa/Khartoum"}},
	"SR": {code: "SR", lang: "nl-SR", timezones: []string{"America/Paramaribo"}},
	"CH": {code: "CH", lang: "de-CH", timezones: []string{"Europe/Zurich"}},
	"SY": {code: "SY", lang: "ar-SY", timezones: []string{"Asia/Damascus"}},
	"TJ": {code: "TJ", lang: "tg-TJ", timezones: []string{"Asia/Dushanbe"}},
	"TZ": {code: "TZ", lang: "sw-TZ", timezones: []string{"Africa/Dar_es_Salaam"}},
	"TL": {code: "TL", lang: "pt-TL", timezones: []string{"Asia/Dili"}},
	"TG": {code: "TG", lang: "fr-TG", timezones: []string{"Africa/Lome"}},
	"TO": {code: "TO", lang: "en-TO", timezones: []string{"Pacific/Tongatapu"}},
	"TT": {code: "TT", lang: "en-TT", timezones: []string{"America/Port_of_Spain"}},
	"TN": {code: "TN", lang: "ar-TN", timezones: []string{"Africa/Tunis"}},
	"TM": {code: "TM", lang: "tk-TM", timezones: []string{"Asia/Ashgabat"}},
	"TV": {code: "TV", lang: "en-TV", timezones: []string{"Pacific/Funafuti"}},
	"UG": {code: "UG", lang: "en-UG", timezones: []string{"Africa/Kampala"}},
	"UA": {code: "UA", lang: "uk-UA", timezones: []string{"Europe/Kyiv"}},
	"UY": {code: "UY", lang: "es-UY", timezones: []string{"America/Montevideo"}},
	"UZ": {code: "UZ", lang: "uz-UZ", timezones: []string{"Asia/Tashkent"}},
	"VU": {code: "VU", lang: "en-VU", timezones: []string{"Pacific/Efate"}},
	"VA": {code: "VA", lang: "it-VA", timezones: []string{"Europe/Vatican"}},
	"VE": {code: "VE", lang: "es-VE", timezones: []string{"America/Caracas"}},
	"YE": {code: "YE", lang: "ar-YE", timezones: []string{"Asia/Aden"}},
	"ZM": {code: "ZM", lang: "en-ZM", timezones: []string{"Africa/Lusaka"}},
	"ZW": {code: "ZW", lang: "en-ZW", timezones: []string{"Africa/Harare"}},
}

var countryCodeAliases = map[string]string{
	"china": "CN", "中国": "CN",
	"united states": "US", "united states of america": "US", "usa": "US", "america": "US", "美国": "US",
	"japan": "JP", "日本": "JP",
	"australia": "AU", "澳大利亚": "AU",
	"singapore": "SG", "新加坡": "SG",
	"united kingdom": "GB", "great britain": "GB", "uk": "GB", "britain": "GB", "英国": "GB",
	"canada": "CA", "加拿大": "CA",
	"south korea": "KR", "korea": "KR", "韩国": "KR",
	"germany": "DE", "德国": "DE",
	"france": "FR", "法国": "FR",
	"italy": "IT", "意大利": "IT",
	"spain": "ES", "西班牙": "ES",
	"netherlands": "NL", "荷兰": "NL",
	"sweden": "SE", "瑞典": "SE",
	"norway": "NO", "挪威": "NO",
	"denmark": "DK", "丹麦": "DK",
	"finland": "FI", "芬兰": "FI",
	"russia": "RU", "russian federation": "RU", "俄罗斯": "RU",
	"india": "IN", "印度": "IN",
	"indonesia": "ID", "印度尼西亚": "ID",
	"malaysia": "MY", "马来西亚": "MY",
	"thailand": "TH", "泰国": "TH",
	"vietnam": "VN", "越南": "VN",
	"philippines": "PH", "菲律宾": "PH",
	"new zealand": "NZ", "新西兰": "NZ",
	"brazil": "BR", "巴西": "BR",
	"mexico": "MX", "墨西哥": "MX",
	"argentina": "AR", "阿根廷": "AR",
	"chile": "CL", "智利": "CL",
	"colombia": "CO", "哥伦比亚": "CO",
	"peru": "PE", "秘鲁": "PE",
	"south africa": "ZA", "南非": "ZA",
	"egypt": "EG", "埃及": "EG",
	"united arab emirates": "AE", "uae": "AE", "阿联酋": "AE",
	"saudi arabia": "SA", "沙特阿拉伯": "SA",
	"turkey": "TR", "土耳其": "TR",
	"israel": "IL", "以色列": "IL",
	"hong kong": "HK", "hong kong sar china": "HK", "中国香港": "HK",
	"macau": "MO", "macao": "MO", "中国澳门": "MO",
	"taiwan": "TW", "中国台湾": "TW",
}

func applyAutoLocaleFingerprintArgs(args []string, countryHint string, timezoneHints ...string) []string {
	parsed := parseFingerprintArgs(args)
	hasLang := false
	hasTimezone := false
	regionCode := ""
	for _, item := range parsed {
		switch item.key {
		case "--fingerprint-region":
			regionCode = normalizeCountryCode(item.val)
		case "--lang":
			hasLang = strings.TrimSpace(item.val) != ""
		case "--timezone":
			hasTimezone = strings.TrimSpace(item.val) != ""
		}
	}

	timezoneHint := ""
	for _, hint := range timezoneHints {
		if timezoneHint = normalizeIPTimezone(hint); timezoneHint != "" {
			break
		}
	}

	code := regionCode
	if code == "" {
		code = normalizeCountryCode(countryHint)
	}
	preset, ok := localePresets[code]

	out := append([]string{}, args...)
	if timezoneHint != "" {
		out = upsertFingerprintArg(out, "--timezone", timezoneHint)
	}
	if regionCode == "" && ok {
		out = append(out, "--fingerprint-region="+preset.code)
	}
	if !hasLang && ok {
		out = append(out, "--lang="+preset.lang)
	}
	if !hasTimezone && timezoneHint == "" && regionCode != "" && ok && len(preset.timezones) > 0 {
		out = append(out, "--timezone="+preset.timezones[0])
	}
	return out
}

func upsertFingerprintArg(args []string, key string, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(args)+1)
	replaced := false
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed == key || strings.HasPrefix(trimmed, prefix) {
			if !replaced {
				out = append(out, prefix+value)
				replaced = true
			}
			continue
		}
		out = append(out, arg)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}

func normalizeCountryCode(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	upper := strings.ToUpper(value)
	if len(upper) == 2 {
		if _, ok := localePresets[upper]; ok {
			return upper
		}
	}
	key := strings.ToLower(value)
	key = strings.ReplaceAll(key, "_", " ")
	key = strings.ReplaceAll(key, "-", " ")
	key = strings.Join(strings.Fields(key), " ")
	if alias := countryCodeAliases[key]; alias != "" {
		return alias
	}
	return ""
}

// Resolve only the launch copy: persisted auto intent must follow a new exit on
// the next launch instead of becoming pinned to today's detected country.
func (a *App) profileLaunchFingerprintIntent(profile *BrowserProfile, proxies []BrowserProxy) browser.FingerprintIntent {
	intent := profile.FingerprintIntent.FingerprintIntent
	if strings.TrimSpace(intent.LocaleIntent.Region) != "" {
		return intent
	}
	// Old profiles may retain manual values even though the region is automatic.
	intent.LocaleIntent = browser.FingerprintLocaleIntent{}
	item, ok := a.profileLaunchProxy(profile, proxies)
	if !ok {
		return intent
	}
	health, ok := parseProxyIPHealth(item.LastIPHealthJSON)
	if !ok {
		return intent
	}
	// A failed probe can still carry the retained country of this same node.
	if preset, ok := localePresets[proxyHealthResultCountryCode(health)]; ok {
		intent.LocaleIntent.Region = preset.code
		intent.LocaleIntent.Lang = preset.lang
		if len(preset.timezones) > 0 {
			intent.LocaleIntent.Timezone = preset.timezones[0]
		}
	}
	if timezone := proxyHealthResultTimezone(health); timezone != "" {
		intent.LocaleIntent.Timezone = timezone
	}
	return intent
}
