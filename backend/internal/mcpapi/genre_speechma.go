package mcpapi

import "github.com/modelcontextprotocol/go-sdk/mcp"

func init() {
	RegisterGenre("speechma", addSpeechmaTools)
}

func addSpeechmaTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_captcha",
		Description: "Get a SpeechMa captcha challenge, store its image as self-hosted temp media, and return the public download URL plus token, expiry, and cookie. Show the image at download_url to the user, then pass the entered code with the token and cookie to speechma_tts. The file is temporary and auto-deleted after 10 minutes.",
	}, speechmaCaptcha)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_tts",
		Description: "Verify a SpeechMa captcha code and generate speech audio (MP3) for text in a chosen voice, stored as self-hosted temp media. Returns the public download URL as structured output when generation finishes synchronously. Use speechma_captcha first to get the token and cookie. Long or busy generations are async: then this returns job_id with job_status processing and no download_url yet — call speechma_poll with that job_id repeatedly (waiting retry_after_seconds between calls) until it returns download_url. Manual polling is also available via HTTP GET: /api/speechma/poll?job_id=<JOB_ID> (English JSON). The final file is temporary and auto-deleted after 10 minutes.",
	}, speechmaTTS)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_poll",
		Description: "Poll an async SpeechMa TTS job by job_id (from speechma_tts). Call repeatedly, waiting retry_after_seconds between calls, until job_status is done and download_url is present. While the job is still queued or processing it returns the same job_id with job_status and retry_after_seconds. Manual polling is also available via HTTP GET: /api/speechma/poll?job_id=<JOB_ID> (returns English JSON, one poll per request). The finished MP3 is stored as self-hosted temp media and auto-deleted after 10 minutes.",
	}, speechmaPoll)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_voices",
		Description: "List voices from the SpeechMa catalogs (studio, hd, api, or all merged: 2,300+ voices), with optional language, gender, and search filters plus limit/offset paging. Use a returned id such as ai-id-id-documentary-m as the voice parameter of speechma_tts; dub voices are for dubbing only.",
	}, speechmaVoices)
}
