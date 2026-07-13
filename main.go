package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	maxbot "github.com/max-messenger/max-bot-api-client-go"
	"github.com/max-messenger/max-bot-api-client-go/schemes"
)

var startTime time.Time

func main() {
	token := os.Getenv("TOKEN")
	if token == "" {
		fmt.Println("Ошибка: переменная TOKEN не задана")
		os.Exit(1)
	}

	if err := LoadSchedule("schedule.json"); err != nil {
		fmt.Printf("Ошибка загрузки расписания: %v\n", err)
		os.Exit(1)
	}

	httpClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	api, err := maxbot.New(token, maxbot.WithHTTPClient(httpClient))
	if err != nil {
		fmt.Printf("Ошибка создания клиента: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())

	info, err := api.Bots.GetBot(ctx)
	if err != nil {
		fmt.Printf("Ошибка подключения к API: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Бот запущен: @%s\n", info.Username)

	startTime = time.Now()

	_, err = api.Bots.PatchBot(ctx, &schemes.BotPatch{
		Description: "Расписание автобусов Тихвина",
		Commands: []schemes.BotCommand{
			{Name: "start", Description: "Главное меню"},
		},
	})
	if err != nil {
		fmt.Printf("Ошибка настройки бота: %v\n", err)
	}

	go func() {
		exit := make(chan os.Signal, 1)
		signal.Notify(exit, syscall.SIGINT, syscall.SIGTERM)
		<-exit
		cancel()
	}()

	for upd := range api.GetUpdates(ctx) {
		updTime := upd.GetUpdateTime()
		if updTime.Before(startTime) {
			continue
		}

		switch u := upd.(type) {
		case *schemes.MessageCreatedUpdate:
			chatID := u.GetChatID()
			text := u.GetText()
			handleMessage(api, ctx, chatID, text)
		case *schemes.BotStartedUpdate:
			sendMainMenu(api, ctx, u.GetChatID())
		case *schemes.MessageCallbackUpdate:
			chatID := u.GetChatID()
			payload := u.Callback.Payload
			callbackID := u.Callback.CallbackID
			api.Messages.AnswerOnCallback(ctx, callbackID, &schemes.CallbackAnswer{})
			if payload != "noop" && u.Message != nil {
				api.Messages.DeleteMessage(ctx, u.Message.Body.Mid)
			}
			handlePayload(api, ctx, chatID, payload)
		}
	}
}

func handleMessage(api *maxbot.Api, ctx context.Context, chatID int64, text string) {
	text = strings.TrimSpace(text)

	if text == "/start" || text == "Начать" {
		sendMainMenu(api, ctx, chatID)
		return
	}

	if text == "🔍 Найти остановку" {
		msg := maxbot.NewMessage().
			SetChat(chatID).
			SetText("Введите название остановки\n(можно народное: Атлант, Магазин, МФЦ и т.д.)")
		api.Messages.Send(ctx, msg)
		return
	}

	routes := FindByStop(text)
	if len(routes) > 0 {
		sendStopInfo(api, ctx, chatID, text, routes)
		return
	}

	sendNotFound(api, ctx, chatID, text)
}

func handlePayload(api *maxbot.Api, ctx context.Context, chatID int64, payload string) {
	parts := strings.SplitN(payload, ":", 2)
	action := parts[0]
	data := ""
	if len(parts) > 1 {
		data = parts[1]
	}

	switch action {
	case "menu":
		sendMainMenu(api, ctx, chatID)
	case "city":
		sendRouteList(api, ctx, chatID, GetCityRoutes(), "ГОРОДСКИЕ")
	case "tvs3":
		sendRouteList(api, ctx, chatID, GetTvs3Routes(), "НА ТВС3")
	case "sub":
		sendRouteList(api, ctx, chatID, allData.SuburbanRoutes, "ПРИГОРОДНЫЕ")
	case "route":
		route := FindByRoute(data)
		if route != nil {
			sendRouteTable(api, ctx, chatID, route)
		}
	case "back_city":
		sendRouteList(api, ctx, chatID, GetCityRoutes(), "ГОРОДСКИЕ")
	case "back_tvs3":
		sendRouteList(api, ctx, chatID, GetTvs3Routes(), "НА ТВС3")
	case "back_sub":
		sendRouteList(api, ctx, chatID, allData.SuburbanRoutes, "ПРИГОРОДНЫЕ")
	case "veples":
		sendRouteList(api, ctx, chatID, allData.VeplesRoutes, "ВЕПСКИЙ ЛЕС")
	case "back_veples":
		sendRouteList(api, ctx, chatID, allData.VeplesRoutes, "ВЕПСКИЙ ЛЕС")
	case "stops":
		route := FindByRoute(data)
		if route != nil {
			sendStopsInfo(api, ctx, chatID, route)
		}
	case "noop":
	case "search":
		msg := maxbot.NewMessage().
			SetChat(chatID).
			SetText("Введите название остановки\n\nПримеры: Атлант, Магазин, МФЦ, Вокзал, Боровая, ТВС")
		api.Messages.Send(ctx, msg)
	}
}

func sendMainMenu(api *maxbot.Api, ctx context.Context, chatID int64) {
	text := "Автобусы Тихвина\n" +
		"─────────────────────\n" +
		"Расписание маршрутов\n\n" +
		"Введите название остановки\n" +
		"или выберите категорию ниже"

	kb := maxbot.InlineKeyboard(
		maxbot.Row(maxbot.Btn("🔍 Найти остановку", "search")),
		maxbot.Row(maxbot.Btn("Городские маршруты", "city")),
		maxbot.Row(maxbot.Btn("Пригородные маршруты", "sub")),
		maxbot.Row(maxbot.Btn("Тихвин - ТВС3 - Тихвин", "tvs3")),
		maxbot.Row(maxbot.Btn("Агентство Вепский лес", "veples")),
	)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(text).
		AddKeyboard(kb)
	api.Messages.Send(ctx, msg)
}

func sendRouteList(api *maxbot.Api, ctx context.Context, chatID int64, routes []Route, title string) {
	text := title + " МАРШРУТЫ\n" +
		"─────────────────────"

	var rows [][]schemes.ButtonInterface
	for i := 0; i < len(routes); i += 4 {
		var row []schemes.ButtonInterface
		for j := i; j < i+4 && j < len(routes); j++ {
			row = append(row, maxbot.Btn(fmt.Sprintf("№%s", routes[j].Number), "route:"+routes[j].Number))
		}
		rows = append(rows, row)
	}
	rows = append(rows, maxbot.Row(maxbot.Btn("Меню", "menu")))

	kb := maxbot.InlineKeyboard(rows...)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(text).
		AddKeyboard(kb)
	api.Messages.Send(ctx, msg)
}

func sendRouteTable(api *maxbot.Api, ctx context.Context, chatID int64, route *Route) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("МАРШРУТ №%s\n", route.Number))
	sb.WriteString(fmt.Sprintf("%s\n", route.Name))
	sb.WriteString(fmt.Sprintf("%s\n", route.Days))
	sb.WriteString("─────────────────────\n")

	var rows [][]schemes.ButtonInterface

	if len(route.Columns) == 1 {
		col := route.Columns[0]
		rows = append(rows, maxbot.Row(maxbot.Btn(col.Name, "noop")))
		for i := 0; i < len(col.Times); i += 4 {
			var row []schemes.ButtonInterface
			for j := i; j < i+4 && j < len(col.Times); j++ {
				row = append(row, maxbot.Btn(col.Times[j], "stops:"+route.Number))
			}
			rows = append(rows, row)
		}
	} else if len(route.Columns) > 1 {
		var headerRow []schemes.ButtonInterface
		for _, col := range route.Columns {
			headerRow = append(headerRow, maxbot.Btn(col.Name, "noop"))
		}
		rows = append(rows, headerRow)

		maxLen := MaxColumnLen(route)
		for i := 0; i < maxLen; i++ {
			var row []schemes.ButtonInterface
			for _, col := range route.Columns {
				if i < len(col.Times) {
					row = append(row, maxbot.Btn(col.Times[i], "stops:"+route.Number))
				} else {
					row = append(row, maxbot.Btn("—", "noop"))
				}
			}
			rows = append(rows, row)
		}
	}

	if tvs3Routes[route.Number] {
		rows = append(rows, maxbot.Row(maxbot.Btn("К списку", "back_tvs3")))
	} else {
		isVeples := false
		for _, r := range allData.VeplesRoutes {
			if r.Number == route.Number {
				isVeples = true
				break
			}
		}
		if isVeples {
			rows = append(rows, maxbot.Row(maxbot.Btn("К списку", "back_veples")))
		} else {
			isCity := false
			for _, r := range allData.CityRoutes {
				if r.Number == route.Number {
					isCity = true
					break
				}
			}
			if isCity {
				rows = append(rows, maxbot.Row(maxbot.Btn("К списку", "back_city")))
			} else {
				rows = append(rows, maxbot.Row(maxbot.Btn("К списку", "back_sub")))
			}
		}
	}
	rows = append(rows, maxbot.Row(maxbot.Btn("Меню", "menu")))

	kb := maxbot.InlineKeyboard(rows...)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(sb.String()).
		AddKeyboard(kb)
	api.Messages.Send(ctx, msg)
}

func sendStopsInfo(api *maxbot.Api, ctx context.Context, chatID int64, route *Route) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("МАРШРУТ №%s\n", route.Number))
	sb.WriteString(fmt.Sprintf("%s\n", route.Name))
	sb.WriteString("─────────────────────\n\n")

	if len(route.Stops) > 0 {
		sb.WriteString("Маршрут следования:\n\n")
		for i, stop := range route.Stops {
			if i == 0 || i == len(route.Stops)-1 {
				sb.WriteString(fmt.Sprintf("▸ %s\n", stop))
			} else {
				sb.WriteString(fmt.Sprintf("  %s\n", stop))
			}
		}
	} else {
		sb.WriteString("Остановки не указаны\n")
	}

	sb.WriteString("\n─────────────────────")

	kb := maxbot.InlineKeyboard(
		maxbot.Row(maxbot.Btn("К расписанию", "route:"+route.Number)),
		maxbot.Row(maxbot.Btn("Меню", "menu")),
	)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(sb.String()).
		AddKeyboard(kb)
	api.Messages.Send(ctx, msg)
}

func sendStopInfo(api *maxbot.Api, ctx context.Context, chatID int64, stopName string, routes []Route) {
	text := fmt.Sprintf("Остановка: %s\n", strings.ToUpper(stopName))
	text += "─────────────────────\n\n"

	var rows [][]schemes.ButtonInterface

	for _, route := range routes {
		var times []string
		if len(route.Columns) > 0 {
			times = route.Columns[0].Times
		}
		nextFrom := NextDeparture(times)
		text += fmt.Sprintf("№%s %s\n", route.Number, route.Name)
		text += fmt.Sprintf("Ближайший: %s\n\n", nextFrom)
		rows = append(rows, maxbot.Row(maxbot.Btn(fmt.Sprintf("Расписание №%s", route.Number), "route:"+route.Number)))
	}

	rows = append(rows, maxbot.Row(maxbot.Btn("Меню", "menu")))

	kb := maxbot.InlineKeyboard(rows...)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(text).
		AddKeyboard(kb)
	api.Messages.Send(ctx, msg)
}

func sendNotFound(api *maxbot.Api, ctx context.Context, chatID int64, query string) {
	text := fmt.Sprintf("Остановка «%s» не найдена\n\n", query) +
		"Попробуйте другое название.\n" +
		"Можно народное: Атлант, Магазин, МФЦ, Техникум"

	kb := maxbot.InlineKeyboard(
		maxbot.Row(maxbot.Btn("Меню", "menu")),
	)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetText(text).
		AddKeyboard(kb)
	api.Messages.Send(ctx, msg)
}
