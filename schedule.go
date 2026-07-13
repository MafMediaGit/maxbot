package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

type Column struct {
	Name  string   `json:"name"`
	Times []string `json:"times"`
}

type Route struct {
	Number  string   `json:"number"`
	Name    string   `json:"name"`
	Days    string   `json:"days"`
	Stops   []string `json:"stops"`
	Columns []Column `json:"columns"`
}

type AllData struct {
	CityRoutes     []Route `json:"city_routes"`
	SuburbanRoutes []Route `json:"suburban_routes"`
	VeplesRoutes   []Route `json:"veples_routes"`
}

var allData AllData

var tvs3Routes = map[string]bool{
	"2": true, "5": true, "12а": true, "56": true,
}

func LoadSchedule(filename string) error {
	file, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("ошибка чтения файла: %w", err)
	}
	return json.Unmarshal(file, &allData)
}

func GetCityRoutes() []Route {
	var result []Route
	for _, route := range allData.CityRoutes {
		if !tvs3Routes[route.Number] {
			result = append(result, route)
		}
	}
	return result
}

func GetTvs3Routes() []Route {
	var result []Route
	for _, route := range allData.CityRoutes {
		if tvs3Routes[route.Number] {
			result = append(result, route)
		}
	}
	return result
}

func FindByRoute(routeNumber string) *Route {
	for i := range allData.CityRoutes {
		if allData.CityRoutes[i].Number == routeNumber {
			return &allData.CityRoutes[i]
		}
	}
	for i := range allData.SuburbanRoutes {
		if allData.SuburbanRoutes[i].Number == routeNumber {
			return &allData.SuburbanRoutes[i]
		}
	}
	for i := range allData.VeplesRoutes {
		if allData.VeplesRoutes[i].Number == routeNumber {
			return &allData.VeplesRoutes[i]
		}
	}
	return nil
}

func FindByStop(stopName string) []Route {
	stopName = strings.ToLower(stopName)
	var result []Route

	for _, route := range allData.CityRoutes {
		if strings.Contains(strings.ToLower(route.Name), stopName) {
			result = append(result, route)
		}
	}
	for _, route := range allData.SuburbanRoutes {
		if strings.Contains(strings.ToLower(route.Name), stopName) {
			result = append(result, route)
		}
	}
	return result
}

func MaxColumnLen(route *Route) int {
	maxLen := 0
	for _, col := range route.Columns {
		if len(col.Times) > maxLen {
			maxLen = len(col.Times)
		}
	}
	return maxLen
}

func NextDeparture(times []string) string {
	now := time.Now()

	for _, dep := range times {
		dep = strings.Replace(dep, " РД", "", -1)
		dep = strings.Replace(dep, " СВ", "", -1)
		dep = strings.Replace(dep, "*", "", -1)

		parts := strings.Split(dep, ":")
		if len(parts) != 2 {
			continue
		}
		h, m := 0, 0
		fmt.Sscanf(parts[0], "%d", &h)
		fmt.Sscanf(parts[1], "%d", &m)

		depTime := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		if depTime.After(now) {
			return dep
		}
	}
	return "Больше нет сегодня"
}

func FormatRouteInfo(route *Route) string {
	now := time.Now()
	isWeekend := now.Weekday() == time.Saturday || now.Weekday() == time.Sunday
	dayType := "Будни"
	if isWeekend {
		dayType = "Выходные"
	}

	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("  МАРШРУТ №%s\n", route.Number))
	sb.WriteString("─────────────────────\n\n")
	sb.WriteString(fmt.Sprintf("  %s\n", route.Name))
	sb.WriteString(fmt.Sprintf("  %s\n", route.Days))
	sb.WriteString(fmt.Sprintf("  Сегодня: %s\n", dayType))

	for _, col := range route.Columns {
		if len(col.Times) > 0 {
			next := NextDeparture(col.Times)
			sb.WriteString("\n─────────────────────\n")
			sb.WriteString(fmt.Sprintf("  %s\n", col.Name))
			sb.WriteString("─────────────────────\n\n")
			for _, dep := range col.Times {
				if strings.Contains(dep, next) && next != "Больше нет сегодня" {
					sb.WriteString(fmt.Sprintf("  > %s  <-- ближайший\n", dep))
				} else {
					sb.WriteString(fmt.Sprintf("    %s\n", dep))
				}
			}
		}
	}

	sb.WriteString("\n─────────────────────\n")
	sb.WriteString(fmt.Sprintf("  %s\n", now.Format("15:04, 02.01.2006")))
	sb.WriteString("─────────────────────")

	return sb.String()
}

func FormatStopInfo(stopName string, routes []Route) string {
	now := time.Now()

	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("  ОСТАНОВКА: %s\n", strings.ToUpper(stopName)))
	sb.WriteString("─────────────────────\n\n")

	if len(routes) == 0 {
		sb.WriteString("  Маршрутов не найдено.\n\n")
		sb.WriteString("  Попробуйте другое название")
		return sb.String()
	}

	sb.WriteString(fmt.Sprintf("  Найдено: %d маршрутов\n\n", len(routes)))

	for _, route := range routes {
		sb.WriteString("─────────────────────\n")
		sb.WriteString(fmt.Sprintf("  №%s  %s\n", route.Number, route.Name))
		sb.WriteString("─────────────────────\n")
		sb.WriteString(fmt.Sprintf("  %s\n", route.Days))

		if len(route.Columns) > 0 {
			next := NextDeparture(route.Columns[0].Times)
			sb.WriteString(fmt.Sprintf("  Ближайший: %s\n", next))
		}

		for _, col := range route.Columns {
			if len(col.Times) > 0 {
				sb.WriteString(fmt.Sprintf("  %s: %s\n", col.Name, strings.Join(col.Times, "  ")))
			}
		}
		sb.WriteString("\n")
	}

	sb.WriteString("─────────────────────\n")
	sb.WriteString(fmt.Sprintf("  %s\n", now.Format("15:04, 02.01.2006")))
	sb.WriteString("─────────────────────")

	return sb.String()
}
