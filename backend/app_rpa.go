package backend

import (
	"context"
	"fmt"
	"trace-browser/backend/internal/rpa"
)

func (a *App) ensureRpaDAO() (*rpa.SQLiteDAO, error) {
	if a == nil {
		return nil, fmt.Errorf("应用尚未初始化")
	}
	if a.rpaDAO == nil {
		if a.db == nil {
			return nil, fmt.Errorf("数据库尚未初始化")
		}
		a.rpaDAO = rpa.NewSQLiteDAO(a.db.GetConn())
	}
	a.rpaAISanitizeOnce.Do(func() { a.rpaAISanitizeErr = a.rpaDAO.SanitizeStoredAIAuditData() })
	if a.rpaAISanitizeErr != nil {
		return nil, a.rpaAISanitizeErr
	}
	return a.rpaDAO, nil
}

func (a *App) RpaWorkflowList() ([]rpa.Workflow, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListWorkflows()
}

func (a *App) RpaWorkflowCreate(input rpa.WorkflowInput) (*rpa.Workflow, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.CreateWorkflow(input)
}

func (a *App) RpaWorkflowUpdate(workflowID string, input rpa.WorkflowInput, expectedRevision *int64) (*rpa.Workflow, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.UpdateWorkflowCAS(workflowID, input, expectedRevision)
}

func (a *App) RpaWorkflowDelete(workflowID string) error {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	return dao.DeleteWorkflow(workflowID)
}

func (a *App) RpaTaskList() ([]rpa.Task, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListTasks()
}

func (a *App) RpaTaskCreate(input rpa.TaskInput) (*rpa.Task, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	task, err := dao.CreateTask(input)
	if err != nil {
		return nil, err
	}
	a.refreshRpaSchedulerSoon()
	return task, nil
}

func (a *App) RpaTaskUpdate(taskID string, input rpa.TaskInput) (*rpa.Task, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	task, err := dao.UpdateTask(taskID, input)
	if err != nil {
		return nil, err
	}
	a.refreshRpaSchedulerSoon()
	return task, nil
}

func (a *App) RpaTaskDelete(taskID string) error {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return err
	}
	if err := dao.DeleteTask(taskID); err != nil {
		return err
	}
	a.refreshRpaSchedulerSoon()
	return nil
}

func (a *App) RpaTaskSetEnabled(taskID string, enabled bool) (*rpa.Task, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	task, err := dao.SetTaskEnabled(taskID, enabled)
	if err != nil {
		return nil, err
	}
	a.refreshRpaSchedulerSoon()
	return task, nil
}

func (a *App) RpaTaskRunNow(taskID string) (*rpa.RunTaskResult, error) {
	return a.rpaTaskRunNowWithContext(context.Background(), taskID)
}

func (a *App) rpaTaskRunNowWithContext(ctx context.Context, taskID string) (*rpa.RunTaskResult, error) {
	if a == nil {
		return nil, fmt.Errorf("应用尚未初始化")
	}
	if a.rpaScheduler == nil {
		a.rpaScheduler = newRpaScheduler(a)
		a.rpaScheduler.Start()
	}
	return a.rpaScheduler.RunTaskNow(ctx, taskID)
}

func (a *App) rpaTaskRunWithTrigger(ctx context.Context, taskID string, triggerType string) (*rpa.RunTaskResult, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	runner := rpa.NewTaskRunner(dao, appRpaWorkflowExecutor{app: a})
	return runner.RunTask(ctx, taskID, triggerType)
}

func (a *App) RpaRunList(taskID string, limit int) ([]rpa.Run, error) {
	dao, err := a.ensureRpaDAO()
	if err != nil {
		return nil, err
	}
	return dao.ListRunsByTask(taskID, limit)
}
