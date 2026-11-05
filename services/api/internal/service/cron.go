package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type cronField struct {
	values map[int]bool
	min    int
	max    int
}

func (f cronField) match(value int) bool {
	return f.values[value]
}

type cronSpec struct {
	minute cronField
	hour   cronField
	dom    cronField
	month  cronField
	dow    cronField

	domRestricted bool
	dowRestricted bool
}

func parseCron(expr string) (cronSpec, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return cronSpec{}, fmt.Errorf("cron 必须是 5 段：分 时 日 月 周")
	}
	minute, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return cronSpec{}, fmt.Errorf("分钟：%w", err)
	}
	hour, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return cronSpec{}, fmt.Errorf("小时：%w", err)
	}
	dom, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return cronSpec{}, fmt.Errorf("日期：%w", err)
	}
	month, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return cronSpec{}, fmt.Errorf("月份：%w", err)
	}
	dow, err := parseCronField(fields[4], 0, 7)
	if err != nil {
		return cronSpec{}, fmt.Errorf("星期：%w", err)
	}
	if dow.values[7] {
		delete(dow.values, 7)
		dow.values[0] = true
	}
	return cronSpec{
		minute: minute, hour: hour, dom: dom, month: month, dow: dow,
		domRestricted: fields[2] != "*" && !strings.HasPrefix(fields[2], "*/"),
		dowRestricted: fields[4] != "*" && !strings.HasPrefix(fields[4], "*/"),
	}, nil
}

func parseCronField(raw string, min, max int) (cronField, error) {
	field := cronField{values: map[int]bool{}, min: min, max: max}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return cronField{}, fmt.Errorf("空字段")
		}
		step := 1
		rangePart := part
		if slash := strings.Index(part, "/"); slash >= 0 {
			rangePart = part[:slash]
			parsed, err := strconv.Atoi(part[slash+1:])
			if err != nil || parsed <= 0 {
				return cronField{}, fmt.Errorf("步长无效")
			}
			step = parsed
		}
		start, end := min, max
		switch {
		case rangePart == "*":
		case strings.Contains(rangePart, "-"):
			bounds := strings.SplitN(rangePart, "-", 2)
			parsedStart, err := strconv.Atoi(bounds[0])
			if err != nil {
				return cronField{}, fmt.Errorf("范围无效")
			}
			parsedEnd, err := strconv.Atoi(bounds[1])
			if err != nil {
				return cronField{}, fmt.Errorf("范围无效")
			}
			start, end = parsedStart, parsedEnd
		default:
			parsed, err := strconv.Atoi(rangePart)
			if err != nil {
				return cronField{}, fmt.Errorf("数值无效")
			}
			start, end = parsed, parsed
		}
		if start < min || end > max || start > end {
			return cronField{}, fmt.Errorf("超出范围 %d-%d", min, max)
		}
		for value := start; value <= end; value += step {
			field.values[value] = true
		}
	}
	if len(field.values) == 0 {
		return cronField{}, fmt.Errorf("没有有效值")
	}
	return field, nil
}

func nextCronTime(spec cronSpec, location *time.Location, after time.Time) (time.Time, error) {
	candidate := after.In(location).Truncate(time.Minute).Add(time.Minute)
	for attempt := 0; attempt < 366*24*60; attempt++ {
		if spec.month.match(int(candidate.Month())) &&
			spec.hour.match(candidate.Hour()) &&
			spec.minute.match(candidate.Minute()) &&
			spec.dayMatches(candidate) {
			return candidate, nil
		}
		candidate = candidate.Add(time.Minute)
	}
	return time.Time{}, fmt.Errorf("没有可计算的下一次运行时间")
}

func (spec cronSpec) dayMatches(value time.Time) bool {
	domOK := spec.dom.match(value.Day())
	dowOK := spec.dow.match(int(value.Weekday()))
	if spec.domRestricted && spec.dowRestricted {
		return domOK || dowOK
	}
	return domOK && dowOK
}
