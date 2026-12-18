package models

import "time"

type DocumentRevision struct {
	Base
	DocID        uint       `gorm:"index;not null" json:"docID"`
	EditorID     uint       `json:"editorID"`
	EditorName   string     `gorm:"size:32" json:"editorName"`
	Title        string     `gorm:"size:200" json:"title"`
	Abstract     string     `gorm:"size:500" json:"abstract"`
	Content      string     `gorm:"type:longtext" json:"content"`
	Tags         []string   `gorm:"type:text;serializer:json" json:"tags"`
	Status       string     `gorm:"size:16" json:"status"`
	Private      bool       `json:"private"`
	SearchHidden bool       `json:"searchHidden"`
	PublishAt    *time.Time `json:"publishAt"`
	ParentID     *uint      `json:"parentID"`
	CategoryID   *uint      `json:"categoryID"`
	SeriesID     *uint      `json:"seriesID"`
	SeriesOrder  int        `json:"seriesOrder"`
	Pinned       bool       `json:"pinned"`
	OpenComment  bool       `json:"openComment"`
	Sort         int        `json:"sort"`
}

// InviteCode 是一次性注册邀请码，只有超级管理员可以创建。
type InviteCode struct {
	Base
	Code          string     `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Note          string     `gorm:"size:100" json:"note"`
	CreatedBy     uint       `json:"createdBy"`
	CreatedByName string     `gorm:"size:32" json:"createdByName"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	UsedBy        *uint      `json:"usedBy"`
	UsedAt        *time.Time `json:"usedAt"`
}

// DocDailyStat 按天聚合内容阅读量，用于后台数据看板。
type DocDailyStat struct {
	Base
	DocID uint   `gorm:"uniqueIndex:idx_doc_day;not null" json:"docID"`
	Day   string `gorm:"size:10;uniqueIndex:idx_doc_day;not null" json:"day"`
	Views int    `json:"views"`
}

// EmailCode 保存邮箱验证码。只存 HMAC 摘要，验证码用后即焚。
type EmailCode struct {
	Base
	Email      string     `gorm:"size:128;index;not null" json:"email"`
	Purpose    string     `gorm:"size:16;index;not null" json:"purpose"`
	CodeHash   string     `gorm:"size:64;not null" json:"-"`
	ExpiresAt  time.Time  `gorm:"index" json:"expiresAt"`
	Attempts   int        `json:"attempts"`
	ConsumedAt *time.Time `json:"consumedAt"`
	IP         string     `gorm:"size:64" json:"ip"`
}

// UserSetting 保留历史偏好列供旧库兼容，已下线字段不再序列化。
type UserSetting struct {
	Base
	UserID             uint   `gorm:"uniqueIndex;not null" json:"userID"`
	OpenFollow         bool   `json:"-"`
	OpenFans           bool   `json:"-"`
	OpenPrivateChat    bool   `json:"openPrivateChat"`
	OpenCommentMessage bool   `json:"openCommentMessage"`
	OpenDiggMessage    bool   `json:"openDiggMessage"`
	OpenFollowMessage  bool   `gorm:"not null" json:"-"`
	OpenAccessMessage  bool   `gorm:"not null" json:"-"`
	EmailNotify        bool   `gorm:"not null;default:false" json:"-"`
	OpenCollect        bool   `json:"-"`
	FeaturedDocID      *uint  `gorm:"index" json:"-"`
	HomeStyle          string `gorm:"size:16" json:"-"`
	// 旧版身份字段仅保留历史数据。
	Title     string `gorm:"size:64" json:"-"`
	Company   string `gorm:"size:64" json:"-"`
	Location  string `gorm:"size:64" json:"-"`
	GithubURL string `gorm:"size:200" json:"-"`
}

// AboutQAItem 是「关于我」里的一条问答。Link 只存站内路径（"/" 开头），
// 由 handler 清洗，渲染端直接当 RouterLink 的 to 用。
type AboutQAItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Link     string `json:"link"`
}

// AboutMilestone 是「关于我」时间线上的人工节点，与自动节点（站点上线、
// 第一篇文章）并存：At 是展示用字符串（"2021" 或 "2026-12"），不做日期解析。
type AboutMilestone struct {
	At    string `json:"at"`
	Title string `json:"title"`
	Note  string `json:"note"`
}

// SiteSetting 是单行站点设置，后台修改后立即生效。
type SiteSetting struct {
	Base
	HomeLeadID    *uint  `json:"homeLeadID"` // nil 为未迁移，0 跟随列表，其他值固定文章。
	SiteName      string `gorm:"size:64" json:"siteName"`
	SiteDesc      string `gorm:"size:255" json:"siteDesc"`
	SiteOwner     string `gorm:"size:64" json:"siteOwner"`
	AllowRegister bool   `json:"allowRegister"`
	LoginCaptcha  bool   `json:"loginCaptcha"`
	QQLogin       *bool  `json:"qqLogin"`
	ICPBeian      string `gorm:"size:64" json:"icpBeian"`
	PoliceBeian   string `gorm:"size:64" json:"policeBeian"`
	// 仅 GitHub 链接继续使用，旧关于页字段保留在数据库中。
	OwnerBio     string `gorm:"size:500" json:"-"`
	OwnerGithub  string `gorm:"size:200" json:"ownerGithub"`
	OwnerEmail   string `gorm:"size:128" json:"-"`
	OwnerTwitter string `gorm:"size:200" json:"-"`
	OwnerSince   int    `json:"-"`
	// 关于页强化字段：长介绍按空行分段、状态行是当前在做的一句话，
	// 问答 / 里程碑 / 此刻在做是 JSON 存 text 的切片（条数与长度在 handler 里拦成 400）。
	OwnerIntro      string           `gorm:"type:text" json:"-"`
	OwnerStatus     string           `gorm:"size:200" json:"-"`
	AboutQA         []AboutQAItem    `gorm:"type:text;serializer:json" json:"-"`
	AboutMilestones []AboutMilestone `gorm:"type:text;serializer:json" json:"-"`
	AboutNow        []string         `gorm:"type:text;serializer:json" json:"-"`
	// NowUpdated 是「此刻在做」的更新日期，形如 2026-12-04；留空表示未标注。
	NowUpdated string `gorm:"size:16" json:"-"`
	// AboutSeeded 是「关于我草稿已写过」的一次性标记：只在种子逻辑里置 true，
	// 之后永不回填——否则作者清空问答与介绍后重启，草稿会自己长回来。
	AboutSeeded bool `gorm:"not null;default:false" json:"-"`
}

// StorageSetting 是单行图片存储设置。密钥加密后保存，接口不会回显。
type StorageSetting struct {
	Base
	Provider       string `gorm:"size:16" json:"provider"`
	QiniuAccessKey string `gorm:"size:512" json:"-"`
	QiniuSecretKey string `gorm:"size:512" json:"-"`
	QiniuBucket    string `gorm:"size:128" json:"qiniuBucket"`
	QiniuDomain    string `gorm:"size:255" json:"qiniuDomain"`
	QiniuRegion    string `gorm:"size:32" json:"qiniuRegion"`
	QiniuPrefix    string `gorm:"size:64" json:"qiniuPrefix"`
}

// GlobalNotice 保留历史公告数据。
type GlobalNotice struct {
	Base
	Title         string `gorm:"size:120;not null" json:"title"`
	Content       string `gorm:"size:1000" json:"content"`
	Link          string `gorm:"size:255" json:"link"`
	CreatedBy     uint   `json:"createdBy"`
	CreatedByName string `gorm:"size:32" json:"createdByName"`
}

// NoticeRead 记录某个用户读过某条全站公告。
type NoticeRead struct {
	Base
	NoticeID uint `gorm:"uniqueIndex:idx_notice_read" json:"noticeID"`
	UserID   uint `gorm:"uniqueIndex:idx_notice_read" json:"userID"`
}

// OperationLog 记录登录、内容与后台管理动作，供超级管理员审计。
type OperationLog struct {
	Base
	UserID     uint   `gorm:"index" json:"userID"`
	Username   string `gorm:"size:32;index" json:"username"`
	Action     string `gorm:"size:32;index;not null" json:"action"`
	TargetType string `gorm:"size:32" json:"targetType"`
	TargetID   uint   `json:"targetID"`
	Detail     string `gorm:"size:500" json:"detail"`
	IP         string `gorm:"size:64" json:"ip"`
	UserAgent  string `gorm:"size:255" json:"userAgent"`
}

// DocAccessRequest 是读者对私密文档（或私密范围内的子文档）发起的阅读申请。
// DocID 指向该文档最近的私密祖先（含自身），即就近的私密阻塞点；
// 审批仅覆盖该节点自身子树中无更内层私密阻塞点的部分，
// 链上每个他人私密节点都需各自的已批准申请，逐级放行。
type DocAccessRequest struct {
	Base
	DocID       uint       `gorm:"uniqueIndex:idx_access_doc_user;not null;index" json:"docID"`
	Doc         Document   `gorm:"foreignKey:DocID" json:"doc"`
	RequesterID uint       `gorm:"uniqueIndex:idx_access_doc_user;not null;index" json:"requesterID"`
	Requester   User       `gorm:"foreignKey:RequesterID" json:"requester"`
	OwnerID     uint       `gorm:"index" json:"ownerID"`
	Status      string     `gorm:"size:16;index;default:pending" json:"status"`
	Note        string     `gorm:"size:300" json:"note"`
	HandledAt   *time.Time `json:"handledAt"`
}

// ViewHistory 记录登录用户最近打开过的内容，用于「浏览历史」。
type ViewHistory struct {
	Base
	UserID uint `gorm:"uniqueIndex:idx_history_user_doc" json:"userID"`
	DocID  uint `gorm:"uniqueIndex:idx_history_user_doc;index" json:"docID"`
}

// Subscriber 是邮件订阅地址。Token 同时用于确认与退订，不向接口回显。
type Subscriber struct {
	Base
	Email       string     `gorm:"size:255;uniqueIndex;not null" json:"email"`
	Token       string     `gorm:"size:64;index;not null" json:"-"`
	Active      bool       `gorm:"not null;default:false" json:"active"`
	ConfirmedAt *time.Time `json:"confirmedAt"`
}
