package rpa

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type InstanceTemplate struct {
	TemplateID string          `json:"templateId"`
	Name       string          `json:"name"`
	Remark     string          `json:"remark"`
	Profile    json.RawMessage `json:"profile"`
	CreatedAt  string          `json:"createdAt"`
	UpdatedAt  string          `json:"updatedAt"`
}

type InstanceTemplateInput struct {
	Name    string          `json:"name"`
	Remark  string          `json:"remark"`
	Profile json.RawMessage `json:"profile"`
}

// TaskInstanceTemplateIDs reads ordered template bindings, including legacy single selections.
func TaskInstanceTemplateIDs(configJSON string) ([]string, error) {
	if strings.TrimSpace(configJSON) == "" {
		return nil, nil
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil || config == nil {
		return nil, fmt.Errorf("RPA 任务配置必须是 JSON 对象")
	}
	legacy, hasLegacy := config["instanceTemplateId"]
	value, hasMultiple := config["instanceTemplateIds"]
	var ids []string
	if hasMultiple {
		if hasLegacy {
			return nil, fmt.Errorf("实例模板配置不能同时包含单选和多选字段")
		}
		if string(value) == "null" || json.Unmarshal(value, &ids) != nil {
			return nil, fmt.Errorf("实例模板列表无效")
		}
	} else if hasLegacy {
		var id string
		if string(legacy) == "null" || json.Unmarshal(legacy, &id) != nil {
			return nil, fmt.Errorf("实例模板 ID 无效")
		}
		ids = []string{id}
	}
	seen := make(map[string]bool, len(ids))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" || id != strings.TrimSpace(id) {
			return nil, fmt.Errorf("实例模板 ID 无效")
		}
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result, nil
}

func (d *SQLiteDAO) ListInstanceTemplates() ([]InstanceTemplate, error) {
	rows, err := d.db.Query(`SELECT template_id, name, remark, profile_json, created_at, updated_at FROM rpa_instance_templates ORDER BY updated_at DESC, template_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []InstanceTemplate{}
	for rows.Next() {
		item, err := scanInstanceTemplate(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *item)
	}
	return result, rows.Err()
}

func scanInstanceTemplate(row scanner) (*InstanceTemplate, error) {
	var item InstanceTemplate
	var profileJSON string
	if err := row.Scan(&item.TemplateID, &item.Name, &item.Remark, &profileJSON, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	item.Profile = json.RawMessage(profileJSON)
	return &item, nil
}

func (d *SQLiteDAO) GetInstanceTemplate(id string) (*InstanceTemplate, error) {
	item, err := scanInstanceTemplate(d.db.QueryRow(`SELECT template_id, name, remark, profile_json, created_at, updated_at FROM rpa_instance_templates WHERE template_id = ?`, strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("实例模板不存在: %s", id)
	}
	return item, err
}

func (d *SQLiteDAO) SaveInstanceTemplate(id string, input InstanceTemplateInput) (*InstanceTemplate, error) {
	id = strings.TrimSpace(id)
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return nil, fmt.Errorf("实例模板名称不能为空")
	}
	var profile map[string]json.RawMessage
	if json.Unmarshal(input.Profile, &profile) != nil || profile == nil {
		return nil, fmt.Errorf("实例模板配置必须是 JSON 对象")
	}
	now := time.Now().Format(time.RFC3339Nano)
	if id == "" {
		id = "instance-template-" + uuid.NewString()
		if _, err := d.db.Exec(`INSERT INTO rpa_instance_templates (template_id, name, remark, profile_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, id, input.Name, strings.TrimSpace(input.Remark), string(input.Profile), now, now); err != nil {
			return nil, err
		}
	} else {
		result, err := d.db.Exec(`UPDATE rpa_instance_templates SET name = ?, remark = ?, profile_json = ?, updated_at = ? WHERE template_id = ?`, input.Name, strings.TrimSpace(input.Remark), string(input.Profile), now, id)
		if err != nil {
			return nil, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, fmt.Errorf("实例模板不存在: %s", id)
		}
	}
	return d.GetInstanceTemplate(id)
}

func (d *SQLiteDAO) DeleteInstanceTemplate(id string) error {
	id = strings.TrimSpace(id)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var references int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM rpa_tasks
 WHERE json_extract(CASE WHEN json_valid(config_json) THEN config_json ELSE '{}' END, '$.instanceTemplateId') = ?
 OR EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(config_json) THEN config_json ELSE '{}' END, '$.instanceTemplateIds') WHERE value = ?)`, id, id).Scan(&references); err != nil {
		return err
	}
	if references > 0 {
		return fmt.Errorf("实例模板已被 %d 个 RPA 任务引用，请先修改或删除关联任务", references)
	}
	result, err := tx.Exec(`DELETE FROM rpa_instance_templates WHERE template_id = ?`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("实例模板不存在: %s", id)
	}
	return tx.Commit()
}

func (d *SQLiteDAO) BindRunInstanceProfile(runInstanceID, profileID string) error {
	if strings.TrimSpace(profileID) == "" {
		return fmt.Errorf("创建的实例 ID 不能为空")
	}
	result, err := d.db.Exec(`UPDATE rpa_run_instances SET profile_id = ? WHERE run_instance_id = ? AND status = ?`, profileID, runInstanceID, RunStatusRunning)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("实例运行记录不存在或已结束")
	}
	return nil
}

// Recheck after obtaining the task write lock so a concurrent template deletion
// cannot leave a task pointing at a missing template.
func validateTaskTemplateReference(tx *sql.Tx, configJSON string) error {
	ids, err := TaskInstanceTemplateIDs(configJSON)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM rpa_instance_templates WHERE template_id = ?`, id).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("实例模板不存在: %s", id)
		}
	}
	return nil
}
