/*package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Обработка Ctrl+C
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		fmt.Println("\n🛑 Останавливаю клиент...")
		cancel()
	}()

	// Получи эти значения на https://my.telegram.org/apps
	appID := 7576155                              // Замени на свой App ID
	appHash := "96b2939ae42d5a5edae62ee1e581e805" // Замени на свой App Hash

	if appID == 0 || appHash == "" {
		log.Fatal("❌ Установи appID и appHash из https://my.telegram.org/apps")
	}

	client := telegram.NewClient(appID, appHash, telegram.Options{})

	authFlow := auth.NewFlow(
		&terminalAuth{},
		auth.SendCodeOptions{},
	)

	fmt.Println("🚀 Запускаем клиент Telegram...")
	fmt.Println("📱 Будут показаны все личные сообщения...")

	if err := client.Run(ctx, func(ctx context.Context) error {
		// Аутентификация
		if err := client.Auth().IfNecessary(ctx, authFlow); err != nil {
			return fmt.Errorf("ошибка аутентификации: %w", err)
		}

		// Получаем информацию о себе
		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("не удалось получить информацию о пользователе: %w", err)
		}

		fmt.Printf("✅ Успешный вход! Пользователь: %s", self.FirstName)
		if self.LastName != "" {
			fmt.Printf(" %s", self.LastName)
		}
		if self.Username != "" {
			fmt.Printf(" (@%s)", self.Username)
		}
		fmt.Printf("\n\n")
		fmt.Println("📞 Ожидаю сообщения... (Ctrl+C для выхода)")

		// Создаем обработчик обновлений через raw client
		raw := tg.NewClient(client)

		// Получаем текущее состояние
		state, err := raw.UpdatesGetState(ctx)
		if err != nil {
			return fmt.Errorf("не удалось получить состояние: %w", err)
		}

		lastPts := state.Pts

		// Основной цикл опроса
		for {
			select {
			case <-ctx.Done():
				return nil
			default:
				// Получаем разницу обновлений
				diff, err := raw.UpdatesGetDifference(ctx, &tg.UpdatesGetDifferenceRequest{
					Pts:  lastPts,
					Date: state.Date,
					Qts:  state.Qts,
				})
				if err != nil {
					log.Printf("Ошибка получения обновлений: %v", err)
					time.Sleep(5 * time.Second)
					continue
				}

				// Обрабатываем разницу
				switch d := diff.(type) {
				case *tg.UpdatesDifference:
					// Новые сообщения и обновления
					for _, msg := range d.NewMessages {
						if message, ok := msg.(*tg.Message); ok {
							handleNewMessage(ctx, raw, message)
						}
					}
					// Обновляем PTS
					if d.State.Pts > 0 {
						lastPts = d.State.Pts
					}

				case *tg.UpdatesDifferenceSlice:
					// Несколько новых сообщений
					for _, msg := range d.NewMessages {
						if message, ok := msg.(*tg.Message); ok {
							handleNewMessage(ctx, raw, message)
						}
					}
					// Обновляем PTS
					if d.IntermediateState.Pts > 0 {
						lastPts = d.IntermediateState.Pts
					} else if len(d.NewMessages) > 0 {
						lastPts++
					}

				case *tg.UpdatesDifferenceEmpty:
					// Нет новых обновлений
					// Продолжаем опрос
				}

				time.Sleep(2 * time.Second)
			}
		}
	}); err != nil {
		log.Fatalf("❌ Ошибка: %v", err)
	}
}

func handleNewMessage(ctx context.Context, raw *tg.Client, message *tg.Message) {
	// Пропускаем исходящие сообщения
	if message.Out {
		return
	}

	// Получаем информацию об отправителе
	var senderName string
	var userID int64

	switch peer := message.PeerID.(type) {
	case *tg.PeerUser:
		userID = peer.UserID
		// Получаем информацию о пользователе
		users, err := raw.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUser{UserID: peer.UserID}})
		if err == nil && len(users) > 0 {
			if user, ok := users[0].(*tg.User); ok {
				senderName = user.FirstName
				if user.LastName != "" {
					senderName += " " + user.LastName
				}
				if user.Username != "" {
					senderName += fmt.Sprintf(" (@%s)", user.Username)
				}
			} else {
				senderName = fmt.Sprintf("Пользователь %d", userID)
			}
		} else {
			senderName = fmt.Sprintf("Пользователь %d", userID)
		}
	case *tg.PeerChat:
		senderName = fmt.Sprintf("Чат %d", peer.ChatID)
		userID = int64(peer.ChatID)
	case *tg.PeerChannel:
		senderName = fmt.Sprintf("Канал %d", peer.ChannelID)
		userID = int64(peer.ChannelID)
	default:
		senderName = "Неизвестный отправитель"
	}

	// Выводим информацию о сообщении
	fmt.Printf("\n💬 НОВОЕ СООБЩЕНИЕ:\n")
	fmt.Printf("   От: %s\n", senderName)
	fmt.Printf("   ID: %d\n", userID)
	fmt.Printf("   Время: %s\n", time.Now().Format("15:04:05"))

	if message.Message != "" {
		fmt.Printf("   Текст: %s\n", message.Message)
	} else {
		fmt.Printf("   Текст: [сообщение без текста]\n")
	}

	// Проверяем медиа
	if message.Media != nil {
		fmt.Printf("   Медиа: есть (тип: %T)\n", message.Media)
	}

	fmt.Printf("   ---\n")
}

// TerminalAuth для ввода данных аутентификации
type terminalAuth struct{}

func (a *terminalAuth) Phone(ctx context.Context) (string, error) {
	var phone string
	fmt.Print("Введите номер телефона (в формате +79991234567): ")
	fmt.Scanln(&phone)
	return phone, nil
}

func (a *terminalAuth) Password(ctx context.Context) (string, error) {
	var password string
	fmt.Print("Введите пароль двухфакторной аутентификации: ")
	fmt.Scanln(&password)
	return password, nil
}

func (a *terminalAuth) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	var code string
	fmt.Print("Введите код из Telegram: ")
	fmt.Scanln(&code)
	return code, nil
}

func (a *terminalAuth) SignUp(ctx context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, fmt.Errorf("регистрация не поддерживается")
}

func (a *terminalAuth) AcceptTermsOfService(ctx context.Context, tos tg.HelpTermsOfService) error {
	return nil
}
*/

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

type SavedMessage struct {
	ID         int64     `json:"id"`
	FromID     int64     `json:"from_id"`
	ChatID     int64     `json:"chat_id"`
	ChatTitle  string    `json:"chat_title"`
	SenderName string    `json:"sender_name"`
	Text       string    `json:"text"`
	Date       time.Time `json:"date"`
	MediaType  string    `json:"media_type,omitempty"`
	IsUnread   bool      `json:"is_unread"`
}

func main() {
	ctx := context.Background()

	// Получи эти значения на https://my.telegram.org/apps
	appID := 777
	// Замени на свой App ID
	appHash := "xxx" // Замени на свой App Hash

	if appID == 0 || appHash == "" {
		log.Fatal("❌ Установи appID и appHash из https://my.telegram.org/apps")
	}

	client := telegram.NewClient(appID, appHash, telegram.Options{})

	authFlow := auth.NewFlow(
		&terminalAuth{},
		auth.SendCodeOptions{},
	)

	fmt.Println("🚀 Запускаем клиент Telegram...")
	fmt.Println("📱 Получаем сообщения из групп за 3 дня...")

	if err := client.Run(ctx, func(ctx context.Context) error {
		// Аутентификация
		if err := client.Auth().IfNecessary(ctx, authFlow); err != nil {
			return fmt.Errorf("ошибка аутентификации: %w", err)
		}

		// Получаем информацию о себе
		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("не удалось получить информацию о пользователе: %w", err)
		}

		fmt.Printf("✅ Успешный вход! Пользователь: %s\n\n", self.FirstName)

		// Используем новый метод для получения диалогов
		raw := tg.NewClient(client)

		// Получаем диалоги с правильным форматом запроса
		// Максимальный лимит
		dialogs, err := raw.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			Limit:      500, // ← МАКСИМУМ
			OffsetPeer: &tg.InputPeerEmpty{},
			OffsetDate: 0,
			OffsetID:   0,
			Hash:       0,
		})

		if err != nil {
			return fmt.Errorf("ошибка получения диалогов: %w", err)
		}

		// Фильтруем только группы и каналы
		var groups []tg.ChatClass
		var savedMessages []SavedMessage

		switch d := dialogs.(type) {
		case *tg.MessagesDialogs:
			for _, chat := range d.Chats {
				if isGroupOrChannel(chat) {
					groups = append(groups, chat)
				}
			}
		case *tg.MessagesDialogsSlice:
			for _, chat := range d.Chats {
				if isGroupOrChannel(chat) {
					groups = append(groups, chat)
				}
			}
		}

		fmt.Printf("📊 Найдено групп/каналов: %d\n", len(groups))

		if len(groups) == 0 {
			fmt.Println("❌ Не найдено групп или каналов")
			return nil
		}

		// Время 3 дня назад
		threeDaysAgo := time.Now().Add(-72 * time.Hour)

		// Получаем сообщения из каждой группы
		for _, chat := range groups {
			messages, err := getMessagesFromChat(ctx, client, chat, threeDaysAgo)
			if err != nil {
				log.Printf("❌ Ошибка получения сообщений из чата: %v", err)
				continue
			}

			if len(messages) > 0 {
				fmt.Printf("💬 Из чата '%s' получено %d сообщений\n", getChatTitle(chat), len(messages))
				savedMessages = append(savedMessages, messages...)
			}
		}

		fmt.Printf("\n💾 Всего получено сообщений: %d\n", len(savedMessages))

		if len(savedMessages) == 0 {
			fmt.Println("🤷 Не найдено сообщений за последние 3 дня")
			return nil
		}

		// Сохраняем в файл
		filename := "telegram_messages.txt"
		if err := saveMessagesToFile(savedMessages, filename); err != nil {
			return fmt.Errorf("ошибка сохранения в файл: %w", err)
		}

		// Пытаемся пометить как прочитанные (необязательно)
		if err := markMessagesAsRead(ctx, client, savedMessages); err != nil {
			log.Printf("⚠️ Не удалось пометить сообщения как прочитанные: %v", err)
		}

		fmt.Printf("✅ Готово! Сообщения сохранены в %s\n", filename)
		return nil

	}); err != nil {
		log.Fatalf("❌ Ошибка: %v", err)
	}
}

func getChatTitle(chat tg.ChatClass) string {
	switch c := chat.(type) {
	case *tg.Channel:
		return c.Title
	case *tg.Chat:
		return c.Title
	default:
		return "Unknown"
	}
}

func isGroupOrChannel(chat tg.ChatClass) bool {
	switch chat.(type) {
	case *tg.Channel, *tg.Chat:
		return true
	default:
		return false
	}
}

func getMessagesFromChat(ctx context.Context, client *telegram.Client, chat tg.ChatClass, since time.Time) ([]SavedMessage, error) {
	raw := tg.NewClient(client)
	var messages []SavedMessage

	var inputPeer tg.InputPeerClass
	var chatID int64
	var chatTitle string

	// Получаем информацию о чате
	switch c := chat.(type) {
	case *tg.Channel:
		inputPeer = &tg.InputPeerChannel{
			ChannelID:  c.ID,
			AccessHash: c.AccessHash,
		}
		chatID = c.ID
		chatTitle = c.Title
	case *tg.Chat:
		inputPeer = &tg.InputPeerChat{
			ChatID: c.ID,
		}
		chatID = c.ID
		chatTitle = c.Title
	default:
		return nil, fmt.Errorf("неподдерживаемый тип чата")
	}

	// Увеличьте лимит сообщений
	history, err := raw.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:  inputPeer,
		Limit: 500, // ← 500 сообщений с каждого чата
		// Добавьте для пагинации сообщений:
		OffsetID:  0,
		AddOffset: 0,
	})
	if err != nil {
		return nil, err
	}

	// Обрабатываем сообщения
	switch h := history.(type) {
	case *tg.MessagesChannelMessages:
		for _, msg := range h.Messages {
			if message, ok := msg.(*tg.Message); ok {
				msgTime := time.Unix(int64(message.Date), 0)

				// Берем сообщения за последние 3 дня
				if msgTime.After(since) {
					savedMsg := SavedMessage{
						ID:         int64(message.ID),
						FromID:     getFromID(message),
						ChatID:     chatID,
						ChatTitle:  chatTitle,
						SenderName: getSenderName(message),
						Text:       message.Message,
						Date:       msgTime,
						IsUnread:   !message.Out, // Сообщения не от нас считаем непрочитанными
					}

					if message.Media != nil {
						savedMsg.MediaType = fmt.Sprintf("%T", message.Media)
					}

					messages = append(messages, savedMsg)
				}
			}
		}
	case *tg.MessagesMessages:
		for _, msg := range h.Messages {
			if message, ok := msg.(*tg.Message); ok {
				msgTime := time.Unix(int64(message.Date), 0)

				if msgTime.After(since) {
					savedMsg := SavedMessage{
						ID:         int64(message.ID),
						FromID:     getFromID(message),
						ChatID:     chatID,
						ChatTitle:  chatTitle,
						SenderName: getSenderName(message),
						Text:       message.Message,
						Date:       msgTime,
						IsUnread:   !message.Out,
					}

					if message.Media != nil {
						savedMsg.MediaType = fmt.Sprintf("%T", message.Media)
					}

					messages = append(messages, savedMsg)
				}
			}
		}
	}

	return messages, nil
}

func getFromID(message *tg.Message) int64 {
	if message.FromID != nil {
		switch from := message.FromID.(type) {
		case *tg.PeerUser:
			return from.UserID
		}
	}
	return 0
}

func getSenderName(message *tg.Message) string {
	if message.FromID != nil {
		switch from := message.FromID.(type) {
		case *tg.PeerUser:
			return fmt.Sprintf("User%d", from.UserID)
		}
	}
	return "Unknown"
}

func saveMessagesToFile(messages []SavedMessage, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	// Заголовок
	file.WriteString("📱 АНАЛИЗ ПЕРЕПИСОК ИЗ TELEGRAM\n")
	file.WriteString("===================================\n\n")

	// Группируем по чатам
	chats := make(map[string][]SavedMessage)
	for _, msg := range messages {
		chats[msg.ChatTitle] = append(chats[msg.ChatTitle], msg)
	}

	// Для каждого чата выводим переписку
	for chatTitle, msgs := range chats {
		file.WriteString(fmt.Sprintf("💬 ЧАТ: %s\n", chatTitle))
		file.WriteString("─────────────────────────────────\n")

		// Сортируем по времени
		sort.Slice(msgs, func(i, j int) bool {
			return msgs[i].Date.Before(msgs[j].Date)
		})

		for _, msg := range msgs {
			timestamp := msg.Date.Format("02.01.2006 15:04")
			status := "📨"
			if !msg.IsUnread {
				status = "📭"
			}

			file.WriteString(fmt.Sprintf("[%s] %s %s: %s\n",
				timestamp, status, msg.SenderName, msg.Text))

			if msg.MediaType != "" {
				file.WriteString(fmt.Sprintf("   📎 Медиа: %s\n", msg.MediaType))
			}
		}
		file.WriteString("\n\n")
	}

	// Сводка
	file.WriteString("===================================\n")
	file.WriteString(fmt.Sprintf("Всего сообщений: %d\n", len(messages)))
	file.WriteString(fmt.Sprintf("Чатов: %d\n", len(chats)))
	file.WriteString(fmt.Sprintf("Период: последние 3 дня\n"))
	file.WriteString(fmt.Sprintf("Сгенерировано: %s\n", time.Now().Format("2006-01-02 15:04:05")))

	return nil
}

func markMessagesAsRead(ctx context.Context, client *telegram.Client, messages []SavedMessage) error {
	raw := tg.NewClient(client)

	// Группируем сообщения по чатам
	chatMessages := make(map[int64][]int)
	for _, msg := range messages {
		if msg.IsUnread {
			chatMessages[msg.ChatID] = append(chatMessages[msg.ChatID], int(msg.ID))
		}
	}

	// Помечаем как прочитанные для каждого чата
	for chatID, msgIDs := range chatMessages {
		if len(msgIDs) > 0 {
			_, err := raw.MessagesReadHistory(ctx, &tg.MessagesReadHistoryRequest{
				Peer:  &tg.InputPeerChat{ChatID: chatID},
				MaxID: msgIDs[len(msgIDs)-1],
			})
			if err != nil {
				return err
			}
		}
	}

	fmt.Printf("✅ Помечено как прочитанные: %d сообщений\n", len(messages))
	return nil
}

// TerminalAuth для ввода данных аутентификации
type terminalAuth struct{}

func (a *terminalAuth) Phone(ctx context.Context) (string, error) {
	var phone string
	fmt.Print("Введите номер телефона (в формате +79991234567): ")
	fmt.Scanln(&phone)
	return phone, nil
}

func (a *terminalAuth) Password(ctx context.Context) (string, error) {
	var password string
	fmt.Print("Введите пароль двухфакторной аутентификации: ")
	fmt.Scanln(&password)
	return password, nil
}

func (a *terminalAuth) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	var code string
	fmt.Print("Введите код из Telegram: ")
	fmt.Scanln(&code)
	return code, nil
}

func (a *terminalAuth) SignUp(ctx context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, fmt.Errorf("регистрация не поддерживается")
}

func (a *terminalAuth) AcceptTermsOfService(ctx context.Context, tos tg.HelpTermsOfService) error {
	return nil
}
