package product

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	decimalPattern = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)$`)
	integerPattern = regexp.MustCompile(`^[+-]?\d+$`)
)

type fieldErrors map[string]string

func (e fieldErrors) add(field, message string) {
	if _, exists := e[field]; !exists {
		e[field] = message
	}
}

type productInput struct {
	SKU      string
	Name     string
	Price    Money
	Stock    int64
	IsActive *bool
}

type listFilter struct {
	Search   string
	IsActive *bool
	Page     int
}

func validateProductBody(body []byte) (productInput, fieldErrors) {
	data := decodeObject(body)
	errs := fieldErrors{}
	input := productInput{}

	if value, ok := validateStringField(data, "sku", 32, errs); ok {
		input.SKU = value
	}
	if value, ok := validateStringField(data, "name", 120, errs); ok {
		input.Name = value
	}
	if value, ok := validatePriceField(data, errs); ok {
		input.Price = value
	}
	if value, ok := validateStockField(data, errs); ok {
		input.Stock = value
	}
	if value, ok := validateIsActiveField(data, errs); ok {
		input.IsActive = value
	}

	return input, errs
}

func parseListFilter(values url.Values) (listFilter, fieldErrors) {
	filter := listFilter{Page: 1}
	errs := fieldErrors{}

	if raw, ok := lastQueryValue(values, "search"); ok && raw != "" {
		if utf8.RuneCountInString(raw) > 120 {
			errs.add("search", maxStringMessage("search", 120))
		} else {
			filter.Search = strings.TrimSpace(raw)
		}
	}

	if raw, ok := lastQueryValue(values, "is_active"); ok && raw != "" {
		switch raw {
		case "1":
			value := true
			filter.IsActive = &value
		case "0":
			value := false
			filter.IsActive = &value
		default:
			errs.add("is_active", "The selected is_active is invalid.")
		}
	}

	if raw, ok := lastQueryValue(values, "page"); ok && raw != "" {
		if !integerPattern.MatchString(raw) {
			errs.add("page", integerMessage("page"))
		} else {
			page, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || page > int64(maxInt()) {
				errs.add("page", integerMessage("page"))
			} else if page < 1 {
				errs.add("page", minMessage("page", "1"))
			} else {
				filter.Page = int(page)
			}
		}
	}

	return filter, errs
}

func decodeObject(body []byte) map[string]json.RawMessage {
	data := map[string]json.RawMessage{}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return data
	}
	if err := json.Unmarshal(trimmed, &data); err != nil || data == nil {
		return map[string]json.RawMessage{}
	}
	return data
}

func lookupField(data map[string]json.RawMessage, field string) (raw []byte, exists bool, isNull bool) {
	value, ok := data[field]
	if !ok {
		return nil, false, false
	}
	value = bytes.TrimSpace(value)
	if bytes.Equal(value, []byte("null")) {
		return nil, true, true
	}
	return value, true, false
}

func validateStringField(data map[string]json.RawMessage, field string, max int, errs fieldErrors) (string, bool) {
	raw, exists, isNull := lookupField(data, field)
	if !exists || isNull {
		errs.add(field, requiredMessage(field))
		return "", false
	}

	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		errs.add(field, stringMessage(field))
		return "", false
	}

	value = strings.TrimSpace(value)
	if value == "" {
		errs.add(field, requiredMessage(field))
		return "", false
	}
	if utf8.RuneCountInString(value) > max {
		errs.add(field, maxStringMessage(field, max))
		return "", false
	}

	return value, true
}

func validatePriceField(data map[string]json.RawMessage, errs fieldErrors) (Money, bool) {
	raw, exists, isNull := lookupField(data, "price")
	if !exists || isNull {
		errs.add("price", requiredMessage("price"))
		return 0, false
	}

	lexeme, status := numericLexeme(raw)
	switch status {
	case "required":
		errs.add("price", requiredMessage("price"))
		return 0, false
	case "numeric":
		errs.add("price", numericMessage("price"))
		return 0, false
	}

	if decimalPlaces(lexeme) > 2 {
		errs.add("price", "The price field must have 0 to 2 decimal places.")
		return 0, false
	}

	cents, negative, overflow, parsed := parsePriceCents(lexeme)
	if !parsed {
		errs.add("price", numericMessage("price"))
		return 0, false
	}
	if overflow {
		if negative {
			errs.add("price", minMessage("price", "0"))
		} else {
			errs.add("price", maxValueMessage("price", "999999999999.99"))
		}
		return 0, false
	}
	if cents < 0 {
		errs.add("price", minMessage("price", "0"))
		return 0, false
	}
	if cents > int64(MaxPriceCents) {
		errs.add("price", maxValueMessage("price", "999999999999.99"))
		return 0, false
	}

	return Money(cents), true
}

func numericLexeme(raw []byte) (string, string) {
	if len(raw) > 0 && raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", "numeric"
		}
		value = strings.TrimSpace(value)
		if value == "" {
			return "", "required"
		}
		if !decimalPattern.MatchString(value) {
			return "", "numeric"
		}
		return value, ""
	}

	if len(raw) == 0 {
		return "", "numeric"
	}
	if raw[0] != '-' && (raw[0] < '0' || raw[0] > '9') {
		return "", "numeric"
	}

	number, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return "", "numeric"
	}

	return strconv.FormatFloat(number, 'f', -1, 64), ""
}

func decimalPlaces(lexeme string) int {
	dot := strings.LastIndexByte(lexeme, '.')
	if dot < 0 {
		return 0
	}
	return len(lexeme) - dot - 1
}

func parsePriceCents(lexeme string) (cents int64, negative bool, overflow bool, ok bool) {
	value := lexeme
	if value == "" {
		return 0, false, false, false
	}
	if value[0] == '+' || value[0] == '-' {
		negative = value[0] == '-'
		value = value[1:]
	}
	if value == "" {
		return 0, false, false, false
	}

	intPart := value
	fracPart := ""
	if dot := strings.IndexByte(value, '.'); dot >= 0 {
		intPart = value[:dot]
		fracPart = value[dot+1:]
	}

	intPart = strings.TrimLeft(intPart, "0")
	if intPart == "" {
		intPart = "0"
	}
	if len(intPart) > 12 {
		return 0, negative, true, true
	}

	integer, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, negative, true, true
	}

	for len(fracPart) < 2 {
		fracPart += "0"
	}
	fraction, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil {
		return 0, false, false, false
	}

	absolute := integer*100 + fraction
	if negative && absolute != 0 {
		return -absolute, true, false, true
	}
	return absolute, false, false, true
}

func validateStockField(data map[string]json.RawMessage, errs fieldErrors) (int64, bool) {
	raw, exists, isNull := lookupField(data, "stock")
	if !exists || isNull {
		errs.add("stock", requiredMessage("stock"))
		return 0, false
	}

	var lexeme string
	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			errs.add("stock", integerMessage("stock"))
			return 0, false
		}
		value = strings.TrimSpace(value)
		if value == "" {
			errs.add("stock", requiredMessage("stock"))
			return 0, false
		}
		lexeme = value
	} else if raw[0] == '-' || (raw[0] >= '0' && raw[0] <= '9') {
		number, err := strconv.ParseFloat(string(raw), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			errs.add("stock", integerMessage("stock"))
			return 0, false
		}
		lexeme = strconv.FormatFloat(number, 'f', -1, 64)
	} else {
		errs.add("stock", integerMessage("stock"))
		return 0, false
	}

	if !integerPattern.MatchString(lexeme) {
		errs.add("stock", integerMessage("stock"))
		return 0, false
	}

	stock, err := strconv.ParseInt(lexeme, 10, 64)
	if err != nil {
		errs.add("stock", integerMessage("stock"))
		return 0, false
	}
	if stock < 0 {
		errs.add("stock", minMessage("stock", "0"))
		return 0, false
	}

	return stock, true
}

func validateIsActiveField(data map[string]json.RawMessage, errs fieldErrors) (*bool, bool) {
	raw, exists, isNull := lookupField(data, "is_active")
	if !exists {
		return nil, true
	}
	if isNull {
		errs.add("is_active", booleanMessage("is_active"))
		return nil, false
	}

	switch string(raw) {
	case "true", "1":
		value := true
		return &value, true
	case "false", "0":
		value := false
		return &value, true
	}

	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err == nil {
			switch value {
			case "1":
				boolean := true
				return &boolean, true
			case "0":
				boolean := false
				return &boolean, true
			}
		}
	}

	errs.add("is_active", booleanMessage("is_active"))
	return nil, false
}

func lastQueryValue(values url.Values, key string) (string, bool) {
	items, ok := values[key]
	if !ok || len(items) == 0 {
		return "", false
	}
	return items[len(items)-1], true
}

func maxInt() int {
	return int(^uint(0) >> 1)
}

func requiredMessage(field string) string {
	return fmt.Sprintf("The %s field is required.", field)
}

func stringMessage(field string) string {
	return fmt.Sprintf("The %s field must be a string.", field)
}

func numericMessage(field string) string {
	return fmt.Sprintf("The %s field must be a number.", field)
}

func integerMessage(field string) string {
	return fmt.Sprintf("The %s field must be an integer.", field)
}

func booleanMessage(field string) string {
	return fmt.Sprintf("The %s field must be true or false.", field)
}

func minMessage(field, min string) string {
	return fmt.Sprintf("The %s field must be at least %s.", field, min)
}

func maxValueMessage(field, max string) string {
	return fmt.Sprintf("The %s field must not be greater than %s.", field, max)
}

func maxStringMessage(field string, max int) string {
	return fmt.Sprintf("The %s field must not be greater than %d characters.", field, max)
}

func uniqueMessage(field string) string {
	return fmt.Sprintf("The %s has already been taken.", field)
}
