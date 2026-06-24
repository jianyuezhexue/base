package log

import (
	"strings"
)

// SensitiveMasker 敏感字段脱敏器
type SensitiveMasker struct {
	fields map[string]map[string]string // table -> field -> maskType
}

// NewSensitiveMasker 创建脱敏器
func NewSensitiveMasker(configs []SensitiveField) *SensitiveMasker {
	m := &SensitiveMasker{
		fields: make(map[string]map[string]string),
	}
	for _, c := range configs {
		if m.fields[c.Table] == nil {
			m.fields[c.Table] = make(map[string]string)
		}
		for _, f := range c.Fields {
			m.fields[c.Table][f] = c.MaskType
		}
	}
	return m
}

// Mask 脱敏处理
func (m *SensitiveMasker) Mask(log *OperationLog) {
	if m == nil || len(m.fields) == 0 {
		return
	}

	// 脱敏请求体
	if log.RequestBody != nil {
		log.RequestBody = m.maskMap(log.RequestBody)
	}

	// 脱敏响应体
	if log.ResponseBody != nil {
		log.ResponseBody = m.maskMap(log.ResponseBody)
	}

	// 脱敏旧值
	if log.OldValue != nil {
		log.OldValue = m.maskValue(log.Table, log.OldValue)
	}

	// 脱敏新值
	if log.NewValue != nil {
		log.NewValue = m.maskValue(log.Table, log.NewValue)
	}
}

// maskMap 脱敏map
func (m *SensitiveMasker) maskMap(v any) any {
	data, ok := v.(map[string]any)
	if !ok {
		return v
	}

	result := make(map[string]any)
	for key, value := range data {
		if nested, ok := value.(map[string]any); ok {
			result[key] = m.maskMap(nested)
			continue
		}

		if str, ok := value.(string); ok {
			result[key] = m.maskField("", key, str)
		} else {
			result[key] = value
		}
	}
	return result
}

// maskValue 脱敏值
func (m *SensitiveMasker) maskValue(table string, v any) any {
	data, ok := v.(map[string]any)
	if !ok {
		return v
	}

	result := make(map[string]any)
	tableFields := m.fields[table]
	allFields := m.fields["*"] // 通配符表

	for key, value := range data {
		if str, ok := value.(string); ok {
			maskType := ""
			if tableFields != nil {
				maskType = tableFields[key]
			}
			if maskType == "" && allFields != nil {
				maskType = allFields[key]
			}
			if maskType != "" {
				result[key] = m.applyMask(maskType, str)
			} else {
				result[key] = value
			}
		} else {
			result[key] = value
		}
	}

	return result
}

// maskField 脱敏字段
func (m *SensitiveMasker) maskField(table, field, value string) string {
	maskType := ""
	if m.fields[table] != nil {
		maskType = m.fields[table][field]
	}
	if maskType == "" && m.fields["*"] != nil {
		maskType = m.fields["*"][field]
	}
	if maskType == "" {
		return value
	}
	return m.applyMask(maskType, value)
}

// applyMask 应用脱敏
func (m *SensitiveMasker) applyMask(maskType, value string) string {
	switch maskType {
	case "hidden":
		return "***"
	case "partial":
		if len(value) <= 4 {
			return "****"
		}
		return value[:2] + "****" + value[len(value)-2:]
	case "phone":
		if len(value) != 11 {
			return value[:3] + "****" + value[len(value)-2:]
		}
		return value[:3] + "****" + value[len(value)-4:]
	case "idcard":
		if len(value) != 18 {
			return value[:4] + "****" + value[len(value)-2:]
		}
		return value[:6] + "********" + value[len(value)-4:]
	case "bankcard":
		if len(value) <= 8 {
			return "****" + value[len(value)-4:]
		}
		return value[:4] + "****" + value[len(value)-4:]
	default:
		return "***"
	}
}

// MaskString 脱敏字符串（工具函数）
func MaskString(value, maskType string) string {
	m := &SensitiveMasker{}
	return m.applyMask(maskType, value)
}

// MaskPhone 脱敏手机号
func MaskPhone(phone string) string {
	if len(phone) != 11 {
		return phone[:3] + "****" + phone[len(phone)-2:]
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

// MaskIDCard 脱敏身份证
func MaskIDCard(idCard string) string {
	if len(idCard) != 18 {
		return idCard[:4] + "****" + idCard[len(idCard)-2:]
	}
	return idCard[:6] + "********" + idCard[len(idCard)-4:]
}

// MaskBankCard 脱敏银行卡
func MaskBankCard(card string) string {
	if len(card) <= 8 {
		return "****" + card[len(card)-4:]
	}
	return card[:4] + "****" + card[len(card)-4:]
}

// MaskName 脱敏姓名
func MaskName(name string) string {
	runes := []rune(name)
	if len(runes) <= 1 {
		return "*"
	}
	if len(runes) == 2 {
		return string(runes[0]) + "*"
	}
	return string(runes[0]) + strings.Repeat("*", len(runes)-2) + string(runes[len(runes)-1])
}

// MaskEmail 脱敏邮箱
func MaskEmail(email string) string {
	atIndex := strings.Index(email, "@")
	if atIndex <= 0 {
		return "***"
	}
	if atIndex <= 2 {
		return email[:1] + "***" + email[atIndex:]
	}
	return email[:2] + "***" + email[atIndex:]
}