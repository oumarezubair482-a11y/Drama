package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// ==========================================
// 📺 INDIAN DRAMA/MOVIE STRUCTS
// ==========================================
type IndianSearchResult struct {
	ID    string
	Title string
	Type  string
	Image string
	URL   string
}

type ConsumetResult struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Image string `json:"image"`
	URL   string `json:"url"`
	Type  string `json:"type"`
}

type ConsumetResponse struct {
	Results []ConsumetResult `json:"results"`
}

type ConsumetEpisode struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type ConsumetInfoResponse struct {
	Title    string            `json:"title"`
	Image    string            `json:"image"`
	Episodes []ConsumetEpisode `json:"episodes"`
}

type ConsumetStreamSource struct {
	URL     string `json:"url"`
	Quality string `json:"quality"`
}

type ConsumetStreamResponse struct {
	Sources []ConsumetStreamSource `json:"sources"`
}

// ==========================================
// 💾 CACHE
// ==========================================
type IndianSession struct {
	Results  []IndianSearchResult
	SenderID string
	DrTitle  string
}

var indianSearchCache = make(map[string]IndianSession)

// ==========================================
// 🔍 MAIN HANDLER
// ==========================================
func handleIndianContent(client *whatsmeow.Client, v *events.Message, args string, cmd string) {
	if args == "" {
		helpMsg := `📺 *INDIAN CONTENT BOT*
━━━━━━━━━━━━━━━━━━━━━━

🎬 *MOVIE:*
  .movie Pathaan
  .movie Jawan
  .movie Gadar 2

📺 *SERIAL:*
  .serial Anupama
  .serial Yeh Rishta
  .serial Kumkum Bhagya
  .serial Kundali Bhagya
  .serial Naagin

━━━━━━━━━━━━━━━━━━━━━━
✅ *Channels:*
  📺 Star Plus
  📺 Colors TV
  📺 Zee TV
  📺 Sony TV
  📺 Star Bharat
  📺 Dangal TV

📥 *Episode Download:*
  .ep 150`
		replyMessage(client, v, helpMsg)
		return
	}

	isNum := true
	for _, c := range strings.TrimSpace(args) {
		if c < '0' || c > '9' {
			isNum = false
			break
		}
	}

	senderID := v.Info.Sender.User

	if isNum {
		session, exists := indianSearchCache[senderID]
		if exists && len(session.Results) > 0 {
			num := 0
			fmt.Sscanf(args, "%d", &num)
			if num >= 1 && num <= len(session.Results) {
				selected := session.Results[num-1]
				replyMessage(client, v, fmt.Sprintf("📺 *%s*\n\n⏳ Episodes fetch ho rahe hain...", selected.Title))
				go fetchAndShowEpisodes(client, v, selected, senderID)
				return
			}
		}
		replyMessage(client, v, "❌ Pehle `.serial Naam` ya `.movie Naam` se search karo!")
		return
	}

	replyMessage(client, v, fmt.Sprintf("🔍 *Searching:* _%s_\n⏳ Zara ruko...", args))
	go searchIndianContent(client, v, args, senderID)
}

// ==========================================
// 🌐 STEP 1: Search
// ==========================================
func searchIndianContent(client *whatsmeow.Client, v *events.Message, query, senderID string) {
	var body []byte
	var success bool

	apis := []string{
		fmt.Sprintf("https://consumet-api.onrender.com/movies/dramacool/%s", url.QueryEscape(query)),
		fmt.Sprintf("https://api.consumet.org/movies/dramacool/%s", url.QueryEscape(query)),
	}

	for _, apiURL := range apis {
		resp, err := http.Get(apiURL)
		if err == nil && resp.StatusCode == 200 {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			success = true
			break
		}
	}

	if !success {
		replyMessage(client, v, "❌ *Server busy hai!*\nThodi der baad dobara try karo.")
		return
	}

	var apiResp ConsumetResponse
	if err := json.Unmarshal(body, &apiResp); err != nil || len(apiResp.Results) == 0 {
		replyMessage(client, v, fmt.Sprintf("❌ *'%s' nahi mila!*\n\nYeh try karo:\n• Anupama\n• Kundali Bhagya\n• Yeh Rishta\n• Pathaan", query))
		return
	}

	results := apiResp.Results
	if len(results) > 8 {
		results = results[:8]
	}

	var indianResults []IndianSearchResult
	for _, r := range results {
		indianResults = append(indianResults, IndianSearchResult{
			ID: r.ID, Title: r.Title, Image: r.Image, URL: r.URL, Type: r.Type,
		})
	}

	indianSearchCache[senderID] = IndianSession{Results: indianResults, SenderID: senderID}

	msg := fmt.Sprintf("🎬 *\"%s\" ke Results:*\n", query)
	msg += "━━━━━━━━━━━━━━━━━━━━━━\n\n"
	for i, r := range indianResults {
		emoji := "📺"
		if strings.Contains(strings.ToLower(r.Type), "movie") {
			emoji = "🎬"
		}
		msg += fmt.Sprintf("%s *%d.* %s\n", emoji, i+1, r.Title)
	}
	msg += "\n━━━━━━━━━━━━━━━━━━━━━━\n"
	msg += "📌 *Number reply karo episodes ke liye*\nMisal: `1` ya `2`"

	replyMessage(client, v, msg)
	react(client, v, "✅")
}

// ==========================================
// 📋 STEP 2: Episodes List
// ==========================================
func fetchAndShowEpisodes(client *whatsmeow.Client, v *events.Message, selected IndianSearchResult, senderID string) {
	var body []byte
	var success bool

	apis := []string{
		fmt.Sprintf("https://consumet-api.onrender.com/movies/dramacool/info?id=%s", url.QueryEscape(selected.ID)),
		fmt.Sprintf("https://api.consumet.org/movies/dramacool/info?id=%s", url.QueryEscape(selected.ID)),
	}

	for _, apiURL := range apis {
		resp, err := http.Get(apiURL)
		if err == nil && resp.StatusCode == 200 {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			success = true
			break
		}
	}

	if !success {
		replyMessage(client, v, "❌ Episodes nahi mile.")
		return
	}

	var info ConsumetInfoResponse
	if err := json.Unmarshal(body, &info); err != nil || len(info.Episodes) == 0 {
		replyMessage(client, v, "❌ Is drama ke episodes abhi available nahi hain.")
		return
	}

	episodes := info.Episodes
	total := len(episodes)

	var epResults []IndianSearchResult
	for _, ep := range episodes {
		epResults = append(epResults, IndianSearchResult{ID: ep.ID, Title: ep.Title, URL: selected.ID})
	}
	indianSearchCache[senderID+"_ep"] = IndianSession{Results: epResults, SenderID: senderID, DrTitle: selected.Title}

	showFrom := total - 10
	if showFrom < 0 {
		showFrom = 0
	}
	recentEps := episodes[showFrom:]

	msg := fmt.Sprintf("📺 *%s*\n", selected.Title)
	msg += fmt.Sprintf("🎬 Total Episodes: *%d*\n", total)
	msg += "━━━━━━━━━━━━━━━━━━━━━━\n\n"
	msg += "📋 *Latest Episodes:*\n\n"
	for i, ep := range recentEps {
		epNum := showFrom + i + 1
		t := ep.Title
		if t == "" {
			t = fmt.Sprintf("Episode %d", epNum)
		}
		msg += fmt.Sprintf("▶️ *%d.* %s\n", epNum, t)
	}
	msg += "\n━━━━━━━━━━━━━━━━━━━━━━\n"
	msg += fmt.Sprintf("📥 *Download:* `.ep %d` ← latest\n", total)
	msg += "Ya koi bhi: `.ep 1`"

	replyMessage(client, v, msg)
	react(client, v, "📺")
}

// ==========================================
// ⬇️ COMMAND: .ep [number]
// ==========================================
func handleIndianEpDownload(client *whatsmeow.Client, v *events.Message, args string) {
	senderID := v.Info.Sender.User
	session, exists := indianSearchCache[senderID+"_ep"]
	if !exists || len(session.Results) == 0 {
		replyMessage(client, v, "❌ *Pehle serial search karo!*\nMisal: `.serial Anupama` → number select karo → `.ep 150`")
		return
	}

	num := 0
	fmt.Sscanf(strings.TrimSpace(args), "%d", &num)
	if num < 1 || num > len(session.Results) {
		replyMessage(client, v, fmt.Sprintf("❌ *1 se %d tak number do!*", len(session.Results)))
		return
	}

	ep := session.Results[num-1]
	title := ep.Title
	if title == "" {
		title = fmt.Sprintf("%s - Episode %d", session.DrTitle, num)
	}

	replyMessage(client, v, fmt.Sprintf("📥 *Downloading...*\n\n📺 *%s*\n🎬 *%s*\n\n⏳ Stream link dhoond raha hoon...", session.DrTitle, title))
	go downloadEpisodeStream(client, v, ep, title)
}

// ==========================================
// 🎬 STEP 3: Stream & Download
// ==========================================
func downloadEpisodeStream(client *whatsmeow.Client, v *events.Message, ep IndianSearchResult, title string) {
	var body []byte
	var success bool

	apis := []string{
		fmt.Sprintf("https://consumet-api.onrender.com/movies/dramacool/watch?episodeId=%s&mediaId=%s", url.QueryEscape(ep.ID), url.QueryEscape(ep.URL)),
		fmt.Sprintf("https://api.consumet.org/movies/dramacool/watch?episodeId=%s&mediaId=%s", url.QueryEscape(ep.ID), url.QueryEscape(ep.URL)),
	}

	for _, apiURL := range apis {
		resp, err := http.Get(apiURL)
		if err == nil && resp.StatusCode == 200 {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			success = true
			break
		}
	}

	if !success {
		replyMessage(client, v, "❌ Stream server connect nahi hua.")
		return
	}

	var streamResp ConsumetStreamResponse
	if err := json.Unmarshal(body, &streamResp); err != nil || len(streamResp.Sources) == 0 {
		replyMessage(client, v, "❌ Episode ka koi source nahi mila.")
		return
	}

	var bestURL, bestQuality string
	for _, src := range streamResp.Sources {
		if strings.Contains(strings.ToLower(src.Quality), "720") {
			bestURL = src.URL
			bestQuality = src.Quality
			break
		}
	}
	if bestURL == "" {
		for _, src := range streamResp.Sources {
			if strings.Contains(strings.ToLower(src.Quality), "480") {
				bestURL = src.URL
				bestQuality = src.Quality
				break
			}
		}
	}
	if bestURL == "" {
		bestURL = streamResp.Sources[0].URL
		bestQuality = streamResp.Sources[0].Quality
	}

	replyMessage(client, v, fmt.Sprintf("✅ *Stream mila!*\n📊 Quality: *%s*\n📥 Download ho raha hai...", bestQuality))

	if strings.Contains(bestURL, ".m3u8") {
		downloadIndianHLS(client, v, bestURL, title)
	} else {
		downloadIndianDirect(client, v, bestURL, title)
	}
}

// ==========================================
// 📥 Direct MP4 Download
// ==========================================
func downloadIndianDirect(client *whatsmeow.Client, v *events.Message, fileURL, title string) {
	doneAnim := make(chan bool)
	animating := true
	stopAnim := func() {
		if animating {
			close(doneAnim)
			animating = false
		}
	}
	defer stopAnim()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		emojis := []string{"⏳", "⏬", "📥", "🔄", "⬇️"}
		i := 0
		for {
			select {
			case <-doneAnim:
				return
			case <-ticker.C:
				react(client, v, emojis[i%len(emojis)])
				i++
			}
		}
	}()

	httpClient := &http.Client{Timeout: 15 * time.Minute}
	resp, err := httpClient.Get(fileURL)
	if err != nil || resp.StatusCode != 200 {
		stopAnim()
		replyMessage(client, v, "⚠️ Direct fail, HLS try karta hoon...")
		downloadIndianHLS(client, v, fileURL, title)
		return
	}
	defer resp.Body.Close()

	tempFile := fmt.Sprintf("./data/indian_%d.mp4", time.Now().UnixNano())
	out, _ := os.Create(tempFile)
	io.Copy(out, resp.Body)
	out.Close()
	defer os.Remove(tempFile)
	stopAnim()
	sendIndianVideo(client, v, tempFile, title)
}

// ==========================================
// 📥 HLS via yt-dlp
// ==========================================
func downloadIndianHLS(client *whatsmeow.Client, v *events.Message, hlsURL, title string) {
	tempFile := fmt.Sprintf("./data/indian_%d.mp4", time.Now().UnixNano())
	defer os.Remove(tempFile)

	doneAnim := make(chan bool)
	animating := true
	stopAnim := func() {
		if animating {
			close(doneAnim)
			animating = false
		}
	}
	defer stopAnim()

	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		emojis := []string{"⏳", "⏬", "📥", "🔄", "⬇️"}
		i := 0
		for {
			select {
			case <-doneAnim:
				return
			case <-ticker.C:
				react(client, v, emojis[i%len(emojis)])
				i++
			}
		}
	}()

	cmd := exec.Command("yt-dlp", "--no-warnings", "--quiet", "-f", "best[height<=720]/best", "--merge-output-format", "mp4", "-o", tempFile, hlsURL)
	err := cmd.Run()
	stopAnim()

	if err != nil {
		replyMessage(client, v, "❌ *Episode download nahi hua!*\nYeh episode server pe nahi hai.")
		return
	}
	sendIndianVideo(client, v, tempFile, title)
}

// ==========================================
// 📤 Send to WhatsApp
// ==========================================
func sendIndianVideo(client *whatsmeow.Client, v *events.Message, filePath, title string) {
	fileInfo, err := os.Stat(filePath)
	if err != nil || fileInfo.Size() < 1000 {
		replyMessage(client, v, "❌ Downloaded file incomplete hai.")
		return
	}

	fileData, err := os.ReadFile(filePath)
	if err != nil {
		replyMessage(client, v, "❌ File read error.")
		return
	}

	const maxSize = 1932735283
	if int64(len(fileData)) > maxSize {
		replyMessage(client, v, "⚠️ *File bari hai, parts mein bhej raha hoon...*")
		parts, splitErr := splitVideoSmart(filePath, 1800.0)
		if splitErr == nil && len(parts) > 0 {
			for i, part := range parts {
				partData, _ := os.ReadFile(part)
				sendIndianVideoToWA(client, v, partData, fmt.Sprintf("%s (Part %d/%d)", title, i+1, len(parts)))
				os.Remove(part)
				time.Sleep(2 * time.Second)
			}
			react(client, v, "✅")
			return
		}
	}

	sendIndianVideoToWA(client, v, fileData, title)
	react(client, v, "✅")
}

func sendIndianVideoToWA(client *whatsmeow.Client, v *events.Message, fileData []byte, title string) {
	react(client, v, "📤")
	uploaded, err := client.Upload(context.Background(), fileData, whatsmeow.MediaVideo)
	if err != nil {
		replyMessage(client, v, "❌ WhatsApp upload fail.")
		return
	}
	caption := fmt.Sprintf("📺 *%s*\n\n🎬 *HINA x LEGEND Bot* ❤️🔥", title)
	client.SendMessage(context.Background(), v.Info.Chat, &waProto.Message{
		VideoMessage: &waProto.VideoMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			Mimetype:      proto.String("video/mp4"),
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(fileData))),
			Caption:       proto.String(caption),
		},
	})
}
