package commands

import "jarmaster-go/cli/agentcli/framework"

func RegisterProjectsAndGroups(r *framework.Registry) {
	r.SetGroupSummary("project", "Jar 项目 CRUD 管理")
	r.SetGroupSummary("war", "War 项目 CRUD 管理")
	r.SetGroupSummary("group", "项目分组管理")

	// Jar Projects
	registerPost(r, postSpec{
		Path:      "project list",
		Summary:   "列出所有 Jar 项目及运行状态",
		Endpoint:  "/api/project/list",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "project-name", Type: framework.FlagString, BodyKey: "projectName", Description: "按项目名称模糊过滤"},
			{Name: "group-guid", Type: framework.FlagString, BodyKey: "groupGuid", Description: "按分组 ID 过滤"},
		},
	})
	registerPost(r, postSpec{
		Path:        "project get",
		Summary:     "查询单个 Jar 项目详情",
		Endpoint:    "/api/project/detail",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
		},
	})
	registerPost(r, postSpec{
		Path:      "project create",
		Summary:   "创建 Jar 项目",
		Endpoint:  "/api/project/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "name", Type: framework.FlagString, BodyKey: "projectName", Description: "项目名称"},
			{Name: "service-name", Type: framework.FlagString, BodyKey: "serviceName", Description: "系统服务名"},
			{Name: "path", Type: framework.FlagString, BodyKey: "jarPackagePath", Description: "Jar 包目录路径"},
			{Name: "port", Type: framework.FlagString, BodyKey: "depolyPort", Description: "部署端口"},
			{Name: "before-param", Type: framework.FlagString, BodyKey: "depolyBeforeParam", Description: "JVM 前置参数"},
			{Name: "after-param", Type: framework.FlagString, BodyKey: "depolyAfterParam", Description: "应用后置参数"},
			{Name: "group-guid", Type: framework.FlagString, BodyKey: "groupGuid", Description: "所属分组 ID"},
			{Name: "java-home", Type: framework.FlagString, BodyKey: "javaHome", Description: "自定义 JAVA_HOME"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "depolyRemark", Description: "备注"},
		},
	})
	registerPost(r, postSpec{
		Path:        "project update",
		Summary:     "更新 Jar 项目配置",
		Endpoint:    "/api/project/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "projectName", Description: "项目名称"},
			{Name: "service-name", Type: framework.FlagString, BodyKey: "serviceName", Description: "系统服务名"},
			{Name: "path", Type: framework.FlagString, BodyKey: "jarPackagePath", Description: "Jar 包目录路径"},
			{Name: "port", Type: framework.FlagString, BodyKey: "depolyPort", Description: "部署端口"},
			{Name: "before-param", Type: framework.FlagString, BodyKey: "depolyBeforeParam", Description: "JVM 前置参数"},
			{Name: "after-param", Type: framework.FlagString, BodyKey: "depolyAfterParam", Description: "应用后置参数"},
			{Name: "group-guid", Type: framework.FlagString, BodyKey: "groupGuid", Description: "所属分组 ID"},
			{Name: "java-home", Type: framework.FlagString, BodyKey: "javaHome", Description: "自定义 JAVA_HOME"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "depolyRemark", Description: "备注"},
		},
	})
	registerPost(r, postSpec{
		Path:        "project delete",
		Summary:     "删除 Jar 项目",
		Endpoint:    "/api/project/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "项目 ID"},
		},
	})

	// War Projects
	registerPost(r, postSpec{
		Path:      "war list",
		Summary:   "列出所有 War 项目",
		Endpoint:  "/api/war/list",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "project-name", Type: framework.FlagString, BodyKey: "projectName", Description: "按名称过滤"},
			{Name: "group-guid", Type: framework.FlagString, BodyKey: "groupGuid", Description: "按分组 ID 过滤"},
		},
	})
	registerPost(r, postSpec{
		Path:        "war get",
		Summary:     "查询单个 War 项目详情",
		Endpoint:    "/api/war/detail",
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "War 项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "War 项目 ID"},
		},
	})
	registerPost(r, postSpec{
		Path:      "war create",
		Summary:   "创建 War 项目",
		Endpoint:  "/api/war/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "name", Type: framework.FlagString, BodyKey: "projectName", Description: "项目名称"},
			{Name: "service-name", Type: framework.FlagString, BodyKey: "serviceName", Description: "服务名"},
			{Name: "path", Type: framework.FlagString, BodyKey: "jarPackagePath", Description: "Tomcat 目录路径"},
			{Name: "port", Type: framework.FlagString, BodyKey: "depolyPort", Description: "端口"},
			{Name: "group-guid", Type: framework.FlagString, BodyKey: "groupGuid", Description: "所属分组 ID"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "depolyRemark", Description: "备注"},
		},
	})
	registerPost(r, postSpec{
		Path:        "war update",
		Summary:     "更新 War 项目配置",
		Endpoint:    "/api/war/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "War 项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "War 项目 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "projectName", Description: "项目名称"},
			{Name: "service-name", Type: framework.FlagString, BodyKey: "serviceName", Description: "服务名"},
			{Name: "path", Type: framework.FlagString, BodyKey: "jarPackagePath", Description: "Tomcat 目录路径"},
			{Name: "port", Type: framework.FlagString, BodyKey: "depolyPort", Description: "端口"},
			{Name: "remark", Type: framework.FlagString, BodyKey: "depolyRemark", Description: "备注"},
		},
	})
	registerPost(r, postSpec{
		Path:        "war delete",
		Summary:     "删除 War 项目",
		Endpoint:    "/api/war/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "projectID", Required: false, Description: "War 项目 ID"}},
		ArgBodyKeys: []string{"projectID"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "projectID", Description: "War 项目 ID"},
		},
	})

	// Groups
	registerPost(r, postSpec{
		Path:     "group list",
		Summary:  "列出所有项目分组",
		Endpoint: "/api/group/list",
	})
	registerPost(r, postSpec{
		Path:        "group get",
		Summary:     "查询分组详情",
		Endpoint:    "/api/group/detail",
		Args:        []framework.ArgSpec{{Name: "groupGuid", Required: false, Description: "分组 ID"}},
		ArgBodyKeys: []string{"groupGuid"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "groupGuid", Description: "分组 ID"},
		},
	})
	registerPost(r, postSpec{
		Path:      "group create",
		Summary:   "创建项目分组",
		Endpoint:  "/api/group/insert",
		AllowBody: true,
		Flags: []framework.FlagSpec{
			{Name: "name", Type: framework.FlagString, BodyKey: "groupName", Description: "分组名称"},
			{Name: "sort-num", Type: framework.FlagString, BodyKey: "sortNum", Description: "排序号"},
		},
	})
	registerPost(r, postSpec{
		Path:        "group update",
		Summary:     "更新项目分组",
		Endpoint:    "/api/group/update",
		AllowBody:   true,
		Args:        []framework.ArgSpec{{Name: "groupGuid", Required: false, Description: "分组 ID"}},
		ArgBodyKeys: []string{"groupGuid"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "groupGuid", Description: "分组 ID"},
			{Name: "name", Type: framework.FlagString, BodyKey: "groupName", Description: "分组名称"},
			{Name: "sort-num", Type: framework.FlagString, BodyKey: "sortNum", Description: "排序号"},
		},
	})
	registerPost(r, postSpec{
		Path:        "group delete",
		Summary:     "删除项目分组",
		Endpoint:    "/api/group/delete",
		Dangerous:   true,
		Args:        []framework.ArgSpec{{Name: "groupGuid", Required: false, Description: "分组 ID"}},
		ArgBodyKeys: []string{"groupGuid"},
		Flags: []framework.FlagSpec{
			{Name: "id", Type: framework.FlagString, BodyKey: "groupGuid", Description: "分组 ID"},
		},
	})
}
