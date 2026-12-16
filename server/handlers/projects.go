package handlers

import (
	"errors"
	"log"
	"net/http"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type projectInput struct {
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Role     string   `json:"role"`
	Period   string   `json:"period"`
	Outcome  string   `json:"outcome"`
	URL      string   `json:"url"`
	RepoURL  string   `json:"repoURL"`
	CoverURL string   `json:"coverURL"`
	Tags     []string `json:"tags"`
	// Visible / Featured / Status / Sort 一律用指针：nil 表示「这次请求没提这个字段，别动」。
	// 用零值会让不含该字段的 PUT（比如只改标题）把隐藏/代表作/归档状态与排序静默重置。
	Visible  *bool   `json:"visible"`
	Featured *bool   `json:"featured"`
	Status   *string `json:"status"`
	Sort     *int    `json:"sort"`
}

// projectOrder 是项目墙的唯一排序口径：代表作优先，其次人工排序，
// 最后按创建时间与 id 兜底。列表、首页、SEO 摘要三处必须共用，否则
// 同一个页面在不同入口会给出不一致的前 N 条。
const projectOrder = "featured DESC, sort ASC, created_at DESC, id DESC"

// 增密字段的入库上限，必须与 models 里的列宽逐字一致（SQLite 不校验长度，
// MySQL 严格模式超宽会变成 500），所以两端都在入库前拦成 400。
const (
	projectRoleLimit    = 64
	projectPeriodLimit  = 32
	projectOutcomeLimit = 200
)

// normalizeProjectStatus 只认 active / archived，第二个返回值表示是否合法。
// 不报 400：Status 是展示分组，不该因为一个手误的枚举值让整次保存失败。
func normalizeProjectStatus(value string) (string, bool) {
	switch trim(value) {
	case models.ProjectStatusArchived:
		return models.ProjectStatusArchived, true
	case models.ProjectStatusActive:
		return models.ProjectStatusActive, true
	}
	return "", false
}

// normalizeProjectInput 清理并校验项目输入字段。
func normalizeProjectInput(in *projectInput) error {
	in.Title = trim(in.Title)
	in.Summary = trim(in.Summary)
	in.Role = trim(in.Role)
	in.Period = trim(in.Period)
	in.Outcome = trim(in.Outcome)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 80 {
		return errProjectInput("项目名称需在 1-80 个字符之间")
	}
	if runeLen(in.Summary) > 300 {
		return errProjectInput("项目简介最多 300 个字符")
	}
	if runeLen(in.Role) > projectRoleLimit {
		return errProjectInput("我的角色最多 64 个字符")
	}
	if runeLen(in.Period) > projectPeriodLimit {
		return errProjectInput("项目周期最多 32 个字符")
	}
	if runeLen(in.Outcome) > projectOutcomeLimit {
		return errProjectInput("项目成果最多 200 个字符")
	}
	if in.Status != nil {
		// 非法枚举值按「这次没提」处理（指针归 nil）：新建回落 active，
		// 更新保持库里原值。回落成 active 会让一次手误把已归档项目悄悄复活。
		if status, ok := normalizeProjectStatus(*in.Status); ok {
			in.Status = &status
		} else {
			in.Status = nil
		}
	}
	// 与身份页的链接同口径（cleanLink）：非 http(s) 的地址存空串而不是报错，
	// 脏协议（javascript:/data:）一律不会被渲染成 <a href>。
	if runeLen(trim(in.URL)) > 500 {
		return errProjectInput("项目主页最多 500 个字符")
	}
	if runeLen(trim(in.RepoURL)) > 500 {
		return errProjectInput("仓库地址最多 500 个字符")
	}
	if runeLen(trim(in.CoverURL)) > 500 {
		return errProjectInput("封面地址最多 500 个字符")
	}
	in.URL = cleanLink(in.URL)
	in.RepoURL = cleanLink(in.RepoURL)
	in.CoverURL = cleanLink(in.CoverURL)
	in.Tags = normalizeTags(in.Tags)
	return nil
}

type errProjectInput string

// Error 返回项目输入校验错误信息。
func (e errProjectInput) Error() string { return string(e) }

// ProjectList 返回公开项目列表。
func (a *API) ProjectList(c *gin.Context) {
	var items []models.Project
	// 代表作优先，其次按人工排序，最后按创建时间兜底——同一 sort 值也有稳定次序。
	if err := a.DB.Where("visible = ?", true).
		Order(projectOrder).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取项目失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// AdminProjectList 返回后台项目列表。
func (a *API) AdminProjectList(c *gin.Context) {
	var items []models.Project
	if err := a.DB.Order(projectOrder).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取项目失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// ProjectCreate 创建项目。
func (a *API) ProjectCreate(c *gin.Context) {
	var in projectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if err := normalizeProjectInput(&in); err != nil {
		bad(c, err.Error())
		return
	}
	visible := true
	if in.Visible != nil {
		visible = *in.Visible
	}
	featured := false
	if in.Featured != nil {
		featured = *in.Featured
	}
	status := models.ProjectStatusActive
	if in.Status != nil {
		status = *in.Status
	}
	sortValue := 0
	if in.Sort != nil {
		sortValue = *in.Sort
	}
	project := models.Project{
		Title:    in.Title,
		Summary:  in.Summary,
		Role:     in.Role,
		Period:   in.Period,
		Outcome:  in.Outcome,
		URL:      in.URL,
		RepoURL:  in.RepoURL,
		CoverURL: in.CoverURL,
		Tags:     in.Tags,
		Visible:  visible,
		Featured: featured,
		Status:   status,
		Sort:     sortValue,
	}
	if err := a.DB.Create(&project).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建项目失败")
		return
	}
	// 首页项目墙也读 projects，写操作后丢弃首页缓存，避免最多 10 秒的旧数据。
	a.home.invalidate()
	a.frontpage.invalidate()
	a.logAction(c, "创建项目", "project", project.ID, project.Title)
	c.JSON(http.StatusCreated, gin.H{"project": project})
}

// ProjectUpdate 更新项目信息。
func (a *API) ProjectUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var project models.Project
	err := a.DB.First(&project, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "项目不存在")
		return
	}
	if err != nil {
		log.Printf("读取项目失败 id=%d: %v", id, err)
		fail(c, http.StatusInternalServerError, "读取项目失败")
		return
	}
	var in projectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if err := normalizeProjectInput(&in); err != nil {
		bad(c, err.Error())
		return
	}
	project.Title = in.Title
	project.Summary = in.Summary
	project.Role = in.Role
	project.Period = in.Period
	project.Outcome = in.Outcome
	project.URL = in.URL
	project.RepoURL = in.RepoURL
	project.CoverURL = in.CoverURL
	project.Tags = in.Tags
	// 指针为 nil 的字段表示这次请求没带，保持库里原值——后台表单是全量提交，
	// 语义不变；但脚本/部分更新不会再把 archived、代表作开关重置成零值。
	if in.Featured != nil {
		project.Featured = *in.Featured
	}
	if in.Status != nil {
		project.Status = *in.Status
	}
	if in.Sort != nil {
		project.Sort = *in.Sort
	}
	if in.Visible != nil {
		project.Visible = *in.Visible
	}
	if err := a.DB.Save(&project).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存项目失败")
		return
	}
	a.home.invalidate()
	a.frontpage.invalidate()
	a.logAction(c, "更新项目", "project", project.ID, project.Title)
	c.JSON(http.StatusOK, gin.H{"project": project})
}

// ProjectDelete 删除项目。
func (a *API) ProjectDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var project models.Project
	if err := a.DB.First(&project, id).Error; err != nil {
		fail(c, http.StatusNotFound, "项目不存在")
		return
	}
	if err := a.DB.Delete(&project).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除项目失败")
		return
	}
	a.home.invalidate()
	a.frontpage.invalidate()
	a.logAction(c, "删除项目", "project", project.ID, project.Title)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
