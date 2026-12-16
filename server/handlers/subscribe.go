package handlers

import (
	"net/http"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// SubscribeUnsubscribe 处理退订链接：保留记录并置为未激活，重复点击也是幂等的。
func (a *API) SubscribeUnsubscribe(c *gin.Context) {
	token := trim(c.Query("token"))
	if token != "" {
		if err := a.DB.Model(&models.Subscriber{}).Where("token = ?", token).Update("active", false).Error; err != nil {
			fail(c, http.StatusInternalServerError, "退订失败")
			return
		}
	}
	c.Redirect(http.StatusFound, strings.TrimRight(trim(a.Cfg.SiteURL), "/")+"/articles?unsubscribed=1")
}
