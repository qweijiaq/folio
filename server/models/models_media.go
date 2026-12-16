package models

type Image struct {
	Base
	UserID   uint   `gorm:"index" json:"userID"`
	User     User   `gorm:"foreignKey:UserID" json:"user"`
	Filename string `gorm:"size:255" json:"filename"`
	Provider string `gorm:"size:16;index" json:"provider"`
	Path     string `gorm:"size:512" json:"-"`
	URL      string `gorm:"size:512" json:"-"`
	MIME     string `gorm:"size:64" json:"mime"`
	Size     int64  `json:"size"`
	Hash     string `gorm:"size:64;index" json:"-"`
}

// 媒体资源类型枚举（13 类，不得增删）。资源下载与 12 类媒体共用 media_assets 表，
// 用 AssetType 区分；每种类型有各自的 MIME 白名单与展示配置。
const (
	AssetImage       = "image"       // 图片作品集
	AssetPhoto       = "photo"       // 摄影集
	AssetGIF         = "gif"         // GIF 动图
	AssetInfographic = "infographic" // 信息图
	AssetWallpaper   = "wallpaper"   // 壁纸
	AssetIconPack    = "iconpack"    // 图标/素材包
	AssetSticker     = "sticker"     // 表情包/贴纸
	AssetColoring    = "coloring"    // 涂色页
	AssetVideo       = "video"       // 视频/演示录屏
	AssetAudio       = "audio"       // 音频/播客
	AssetSlides      = "slides"      // 幻灯片
	AssetEbook       = "ebook"       // 电子书/小册子
	AssetDownload    = "download"    // 资源下载

	MediaStatusPublished = "published"
	MediaStatusHidden    = "hidden"
)

// AssetTypes 返回全部合法媒体类型，供上传/列表校验。
func AssetTypes() []string {
	return []string{
		AssetImage, AssetPhoto, AssetGIF, AssetInfographic, AssetWallpaper,
		AssetIconPack, AssetSticker, AssetColoring, AssetVideo, AssetAudio,
		AssetSlides, AssetEbook, AssetDownload,
	}
}

// IsAssetType 判断某值是否为合法的媒体类型。
func IsAssetType(t string) bool {
	switch t {
	case AssetImage, AssetPhoto, AssetGIF, AssetInfographic, AssetWallpaper,
		AssetIconPack, AssetSticker, AssetColoring, AssetVideo, AssetAudio,
		AssetSlides, AssetEbook, AssetDownload:
		return true
	}
	return false
}

// MediaAsset 是路径 D 的统一媒体资源：文件 + 元数据。12 类媒体与资源下载共用此表，
// 不各建各的表。Extra 保存类型专属的 JSON 字符串（EXIF/章节/配色等），
// 之所以不用 map 是因为本项目的 serializer:json 对 map 支持未经测试，string 最稳。
type MediaAsset struct {
	Base
	AssetType     string   `gorm:"size:24;index;not null" json:"assetType"`
	Title         string   `gorm:"size:200;not null" json:"title"`
	Description   string   `gorm:"size:1000" json:"description"`
	FileURL       string   `gorm:"size:512;not null" json:"fileURL"`
	ThumbURL      string   `gorm:"size:512" json:"thumbURL"`
	MIMEType      string   `gorm:"size:64" json:"mimeType"`
	Size          int64    `json:"size"`
	Width         int      `json:"width"`
	Height        int      `json:"height"`
	Duration      int      `json:"duration"`  // 秒，video/audio
	PageCount     int      `json:"pageCount"` // slides/ebook
	Tags          []string `gorm:"type:text;serializer:json" json:"tags"`
	Extra         string   `gorm:"type:text" json:"extra"` // JSON 字符串：EXIF/配色/涂色参数
	Status        string   `gorm:"size:16;index;default:published" json:"status"`
	Sort          int      `json:"sort"`
	ViewCount     int      `json:"viewCount"`
	DownloadCount int      `json:"downloadCount"`
	// 落库与去重：Provider/Path/Hash 与 Image 表同口径，便于复用 storage.Manager。
	AuthorID uint   `gorm:"index" json:"authorID"`
	Provider string `gorm:"size:16;index" json:"provider"`
	Path     string `gorm:"size:512" json:"-"`
	Hash     string `gorm:"size:64;index" json:"-"`
}

// TableName 返回对应数据表名。
func (MediaAsset) TableName() string { return "media_assets" }

// AIProviderKey 保存用户自己选择记忆的 AI Key，落库前加密。
type AIProviderKey struct {
	Base
	UserID   uint   `gorm:"uniqueIndex:idx_ai_key_user_provider;not null" json:"userID"`
	Provider string `gorm:"size:32;uniqueIndex:idx_ai_key_user_provider;not null" json:"provider"`
	Key      string `gorm:"size:1024" json:"-"`
}

// TableName 返回 AI 密钥数据表名。
func (AIProviderKey) TableName() string { return "ai_provider_keys" }

// AIFeedback 保留历史回答评价。
type AIFeedback struct {
	Base
	UserID   uint   `gorm:"index;not null" json:"userID"`
	Provider string `gorm:"size:32" json:"provider"`
	Model    string `gorm:"size:100" json:"model"`
	Question string `gorm:"size:500" json:"question"`
	Answer   string `gorm:"size:800" json:"answer"`
	Helpful  bool   `json:"helpful"`
}

// TableName 返回 AI 反馈数据表名。
func (AIFeedback) TableName() string { return "ai_feedback" }

// AISummarySetting 是超级管理员配置的 AI 摘要服务，单行记录，Key 加密保存。
type AISummarySetting struct {
	Base
	Provider string `gorm:"size:32" json:"provider"`
	Model    string `gorm:"size:100" json:"model"`
	APIKey   string `gorm:"size:1024" json:"-"`
	Enabled  bool   `gorm:"not null;default:false" json:"enabled"`
}

// TableName 返回 AI 摘要设置数据表名。
func (AISummarySetting) TableName() string { return "ai_summary_settings" }

// DocumentRevision 保存内容的历史版本，用于查看和回滚。
