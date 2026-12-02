package admin

const dashboardHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>XAlfred 管理后台</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; background: #f5f5f7; }
        .container { max-width: 1400px; margin: 0 auto; padding: 20px; }
        .header { background: white; padding: 20px; border-radius: 12px; margin-bottom: 20px; box-shadow: 0 2px 8px rgba(0,0,0,0.1); }
        .header h1 { font-size: 28px; color: #1d1d1f; }
        .nav { display: flex; gap: 10px; margin-top: 15px; }
        .nav button { padding: 10px 20px; border: none; background: #f5f5f7; cursor: pointer; border-radius: 8px; font-size: 14px; }
        .nav button.active { background: #007aff; color: white; }
        .card { background: white; padding: 20px; border-radius: 12px; margin-bottom: 20px; box-shadow: 0 2px 8px rgba(0,0,0,0.1); }
        .card h2 { font-size: 20px; margin-bottom: 15px; color: #1d1d1f; }
        table { width: 100%; border-collapse: collapse; }
        th, td { padding: 12px; text-align: left; border-bottom: 1px solid #e5e5ea; }
        th { font-weight: 600; color: #86868b; font-size: 12px; text-transform: uppercase; }
        td { font-size: 14px; }
        .btn { padding: 6px 12px; border: none; border-radius: 6px; cursor: pointer; font-size: 13px; }
        .btn-primary { background: #007aff; color: white; }
        .btn-danger { background: #ff3b30; color: white; }
        .btn-success { background: #34c759; color: white; }
        .btn-small { padding: 4px 8px; font-size: 12px; }
        .form-group { margin-bottom: 15px; }
        .form-group label { display: block; margin-bottom: 5px; font-weight: 500; font-size: 14px; }
        .form-group input, .form-group select, .form-group textarea { width: 100%; padding: 8px 12px; border: 1px solid #d2d2d7; border-radius: 6px; font-size: 14px; }
        .login-box { max-width: 400px; margin: 100px auto; }
        .stats-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 15px; margin-bottom: 20px; }
        .stat-card { background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); color: white; padding: 20px; border-radius: 12px; }
        .stat-card h3 { font-size: 14px; opacity: 0.9; margin-bottom: 8px; }
        .stat-card .value { font-size: 32px; font-weight: 700; }
        .hidden { display: none; }
        .badge { padding: 4px 8px; border-radius: 4px; font-size: 11px; font-weight: 600; }
        .badge-success { background: #d1f2dd; color: #30a14e; }
        .badge-danger { background: #ffdce0; color: #d1242f; }
        .badge-warning { background: #fff4ce; color: #bf8700; }
        .modal { display: none; position: fixed; top: 0; left: 0; width: 100%; height: 100%; background: rgba(0,0,0,0.5); z-index: 1000; }
        .modal.show { display: flex; align-items: center; justify-content: center; }
        .modal-content { background: white; padding: 30px; border-radius: 12px; max-width: 500px; width: 90%; }
        .modal-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; }
        .modal-close { cursor: pointer; font-size: 24px; color: #86868b; }
        .alert { padding: 12px; border-radius: 8px; margin-bottom: 15px; }
        .alert-error { background: #ffdce0; color: #d1242f; }
        .alert-success { background: #d1f2dd; color: #30a14e; }
    </style>
</head>
<body>
    <div id="loginScreen" class="container">
        <div class="login-box card">
            <h2>管理员登录</h2>
            <div id="loginError" class="alert alert-error hidden"></div>
            <form id="loginForm">
                <div class="form-group">
                    <label>用户名</label>
                    <input type="text" id="username" required>
                </div>
                <div class="form-group">
                    <label>密码</label>
                    <input type="password" id="password" required>
                </div>
                <button type="submit" class="btn btn-primary" style="width: 100%;">登录</button>
            </form>
        </div>
    </div>

    <div id="mainScreen" class="container hidden">
        <div class="header">
            <h1>XAlfred 管理后台</h1>
            <div class="nav">
                <button class="active" data-tab="stats">使用统计</button>
                <button data-tab="users">用户管理</button>
                <button data-tab="config">配额配置</button>
                <button onclick="logout()">退出登录</button>
            </div>
        </div>

        <div id="statsTab" class="tab-content">
            <div class="stats-grid">
                <div class="stat-card">
                    <h3>总请求数</h3>
                    <div class="value" id="totalRequests">-</div>
                </div>
                <div class="stat-card" style="background: linear-gradient(135deg, #f093fb 0%, #f5576c 100%);">
                    <h3>回答率</h3>
                    <div class="value" id="answerRate">-</div>
                </div>
                <div class="stat-card" style="background: linear-gradient(135deg, #4facfe 0%, #00f2fe 100%);">
                    <h3>平均延迟</h3>
                    <div class="value" id="avgLatency">-</div>
                </div>
            </div>
            <div class="card">
                <h2>使用趋势</h2>
                <div class="form-group">
                    <label>统计维度</label>
                    <select id="statsGroupBy" onchange="loadStats()">
                        <option value="day">按天</option>
                        <option value="user">按用户</option>
                        <option value="kind">按类型</option>
                        <option value="client">按客户端</option>
                    </select>
                </div>
                <div id="statsTable"></div>
            </div>
        </div>

        <div id="usersTab" class="tab-content hidden">
            <div class="card">
                <h2>用户列表</h2>
                <div class="form-group">
                    <input type="text" id="userSearch" placeholder="搜索用户..." onchange="loadUsers()">
                </div>
                <div id="usersTable"></div>
            </div>
        </div>

        <div id="configTab" class="tab-content hidden">
            <div class="card">
                <h2>全局配额配置</h2>
                <div id="configError" class="alert alert-error hidden"></div>
                <div id="configSuccess" class="alert alert-success hidden"></div>
                <form id="configForm">
                    <div class="form-group">
                        <label>免费版最大连接器数</label>
                        <input type="number" id="freeMaxConnectors" required>
                    </div>
                    <div class="form-group">
                        <label>免费版月度请求限制</label>
                        <input type="number" id="freeMonthlyRequests" required>
                    </div>
                    <div class="form-group">
                        <label>启用计费限制</label>
                        <select id="billingEnforcement">
                            <option value="false">关闭（TestFlight）</option>
                            <option value="true">开启</option>
                        </select>
                    </div>
                    <button type="submit" class="btn btn-primary">保存配置</button>
                </form>
            </div>
        </div>
    </div>

    <div id="userModal" class="modal">
        <div class="modal-content">
            <div class="modal-header">
                <h2 id="modalUserName">用户详情</h2>
                <span class="modal-close" onclick="closeUserModal()">&times;</span>
            </div>
            <div id="modalContent"></div>
        </div>
    </div>

    <script>
        let currentUser = null;

        document.getElementById('loginForm').addEventListener('submit', async (e) => {
            e.preventDefault();
            const username = document.getElementById('username').value;
            const password = document.getElementById('password').value;
            try {
                const resp = await fetch('/api/v1/admin/login', {
                    method: 'POST',
                    headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify({username, password})
                });
                const data = await resp.json();
                if (data.code === 0) {
                    document.getElementById('loginScreen').classList.add('hidden');
                    document.getElementById('mainScreen').classList.remove('hidden');
                    loadStats();
                } else {
                    document.getElementById('loginError').textContent = data.message;
                    document.getElementById('loginError').classList.remove('hidden');
                }
            } catch (err) {
                document.getElementById('loginError').textContent = '登录失败';
                document.getElementById('loginError').classList.remove('hidden');
            }
        });

        async function logout() {
            await fetch('/api/v1/admin/logout', {method: 'POST'});
            location.reload();
        }

        document.querySelectorAll('.nav button[data-tab]').forEach(btn => {
            btn.addEventListener('click', () => {
                const tab = btn.dataset.tab;
                document.querySelectorAll('.nav button').forEach(b => b.classList.remove('active'));
                btn.classList.add('active');
                document.querySelectorAll('.tab-content').forEach(t => t.classList.add('hidden'));
                document.getElementById(tab + 'Tab').classList.remove('hidden');
                if (tab === 'stats') loadStats();
                if (tab === 'users') loadUsers();
                if (tab === 'config') loadConfig();
            });
        });

        async function loadStats() {
            const groupBy = document.getElementById('statsGroupBy').value;
            const resp = await fetch('/api/v1/admin/stats/usage?groupBy=' + groupBy + '&days=30');
            const data = await resp.json();
            if (data.code === 0) {
                const stats = data.data.stats;
                let totalReq = 0, totalAns = 0, totalLatency = 0, latencyCount = 0;
                stats.forEach(s => {
                    totalReq += s.requestCount;
                    totalAns += s.answeredCount;
                    if (s.avgLatencyMs) {
                        totalLatency += s.avgLatencyMs;
                        latencyCount++;
                    }
                });
                document.getElementById('totalRequests').textContent = totalReq;
                document.getElementById('answerRate').textContent = totalReq > 0 ? Math.round(totalAns/totalReq*100) + '%' : '0%';
                document.getElementById('avgLatency').textContent = latencyCount > 0 ? Math.round(totalLatency/latencyCount) + 'ms' : '-';
                
                let html = '<table><thead><tr>';
                if (groupBy === 'day') html += '<th>日期</th>';
                if (groupBy === 'user') html += '<th>用户ID</th>';
                if (groupBy === 'kind') html += '<th>类型</th>';
                if (groupBy === 'client') html += '<th>客户端</th>';
                html += '<th>请求数</th><th>回答数</th><th>平均延迟</th></tr></thead><tbody>';
                stats.forEach(s => {
                    html += '<tr>';
                    if (groupBy === 'day') html += '<td>' + (s.date || '-') + '</td>';
                    if (groupBy === 'user') html += '<td>' + (s.userID || '-') + '</td>';
                    if (groupBy === 'kind') html += '<td>' + (s.kind || '-') + '</td>';
                    if (groupBy === 'client') html += '<td>' + (s.clientName || '未知') + '</td>';
                    html += '<td>' + s.requestCount + '</td>';
                    html += '<td>' + s.answeredCount + '</td>';
                    html += '<td>' + (s.avgLatencyMs ? Math.round(s.avgLatencyMs) + 'ms' : '-') + '</td>';
                    html += '</tr>';
                });
                html += '</tbody></table>';
                document.getElementById('statsTable').innerHTML = html;
            }
        }

        async function loadUsers() {
            const search = document.getElementById('userSearch').value;
            const resp = await fetch('/api/v1/admin/users?search=' + encodeURIComponent(search) + '&pageSize=50');
            const data = await resp.json();
            if (data.code === 0) {
                const users = data.data.users;
                let html = '<table><thead><tr><th>用户ID</th><th>姓名</th><th>邮箱</th><th>计划</th><th>注册时间</th><th>操作</th></tr></thead><tbody>';
                users.forEach(u => {
                    html += '<tr>';
                    html += '<td>' + u.id + '</td>';
                    html += '<td>' + u.displayName + '</td>';
                    html += '<td>' + (u.email || '-') + '</td>';
                    html += '<td><span class="badge ' + (u.planType === 'pro' ? 'badge-success' : 'badge-warning') + '">' + u.planType + '</span></td>';
                    html += '<td>' + new Date(u.createdAt).toLocaleDateString() + '</td>';
                    html += '<td><button class="btn btn-primary btn-small" onclick="viewUser(\'' + u.id + '\')">查看</button></td>';
                    html += '</tr>';
                });
                html += '</tbody></table>';
                document.getElementById('usersTable').innerHTML = html;
            }
        }

        async function viewUser(userId) {
            const resp = await fetch('/api/v1/admin/users/' + userId);
            const data = await resp.json();
            if (data.code === 0) {
                currentUser = data.data.user;
                const user = data.data.user;
                const connectors = data.data.connectors;
                document.getElementById('modalUserName').textContent = user.displayName;
                let html = '<div><strong>ID:</strong> ' + user.id + '</div>';
                html += '<div><strong>邮箱:</strong> ' + (user.email || '-') + '</div>';
                html += '<div><strong>计划:</strong> ' + user.planType + '</div>';
                html += '<div style="margin-top: 20px;"><strong>连接器:</strong></div>';
                html += '<table style="margin-top: 10px;"><thead><tr><th>名称</th><th>状态</th><th>操作</th></tr></thead><tbody>';
                connectors.forEach(c => {
                    html += '<tr><td>' + c.name + '</td>';
                    html += '<td>' + (c.revokedAt ? '<span class="badge badge-danger">已禁用</span>' : '<span class="badge badge-success">活跃</span>') + '</td>';
                    html += '<td>';
                    if (c.revokedAt) {
                        html += '<button class="btn btn-success btn-small" onclick="enableConnector(\'' + user.id + '\',\'' + c.id + '\')">启用</button>';
                    } else {
                        html += '<button class="btn btn-danger btn-small" onclick="disableConnector(\'' + user.id + '\',\'' + c.id + '\')">禁用</button>';
                    }
                    html += '</td></tr>';
                });
                html += '</tbody></table>';
                html += '<div style="margin-top: 20px;"><button class="btn btn-primary" onclick="showPlanForm()">修改计划</button> ';
                html += '<button class="btn btn-primary" onclick="showQuotaForm()">设置配额</button></div>';
                document.getElementById('modalContent').innerHTML = html;
                document.getElementById('userModal').classList.add('show');
            }
        }

        function closeUserModal() {
            document.getElementById('userModal').classList.remove('show');
        }

        async function disableConnector(userId, connectorId) {
            await fetch('/api/v1/admin/users/' + userId + '/connectors/' + connectorId + '/disable', {method: 'POST'});
            viewUser(userId);
        }

        async function enableConnector(userId, connectorId) {
            await fetch('/api/v1/admin/users/' + userId + '/connectors/' + connectorId + '/enable', {method: 'POST'});
            viewUser(userId);
        }

        function showPlanForm() {
            const html = '<div class="form-group"><label>计划类型</label><select id="planType"><option value="free">Free</option><option value="pro">Pro</option></select></div>' +
                '<div class="form-group"><label>过期时间 (可选)</label><input type="date" id="planExpires"></div>' +
                '<div class="form-group"><label>备注</label><textarea id="planNotes"></textarea></div>' +
                '<button class="btn btn-primary" onclick="savePlan()">保存</button>';
            document.getElementById('modalContent').innerHTML = html;
        }

        async function savePlan() {
            const planType = document.getElementById('planType').value;
            const expiresInput = document.getElementById('planExpires').value;
            const notes = document.getElementById('planNotes').value;
            const body = {planType, notes: notes || null};
            if (expiresInput) body.expiresAt = new Date(expiresInput).toISOString();
            await fetch('/api/v1/admin/users/' + currentUser.id + '/plan', {
                method: 'POST',
                headers: {'Content-Type': 'application/json'},
                body: JSON.stringify(body)
            });
            viewUser(currentUser.id);
        }

        function showQuotaForm() {
            const html = '<div class="form-group"><label>最大连接器数 (留空使用默认)</label><input type="number" id="quotaMaxConnectors"></div>' +
                '<div class="form-group"><label>月度请求数 (留空使用默认)</label><input type="number" id="quotaMonthlyRequests"></div>' +
                '<div class="form-group"><label>备注</label><textarea id="quotaNotes"></textarea></div>' +
                '<button class="btn btn-primary" onclick="saveQuota()">保存</button>';
            document.getElementById('modalContent').innerHTML = html;
        }

        async function saveQuota() {
            const maxConnectors = document.getElementById('quotaMaxConnectors').value;
            const monthlyRequests = document.getElementById('quotaMonthlyRequests').value;
            const notes = document.getElementById('quotaNotes').value;
            const body = {
                maxConnectors: maxConnectors ? parseInt(maxConnectors) : null,
                monthlyRequests: monthlyRequests ? parseInt(monthlyRequests) : null,
                notes: notes || null
            };
            await fetch('/api/v1/admin/users/' + currentUser.id + '/quota', {
                method: 'POST',
                headers: {'Content-Type': 'application/json'},
                body: JSON.stringify(body)
            });
            viewUser(currentUser.id);
        }

        async function loadConfig() {
            const resp = await fetch('/api/v1/admin/config');
            const data = await resp.json();
            if (data.code === 0) {
                const config = data.data.config;
                document.getElementById('freeMaxConnectors').value = config.free_max_connectors || '1';
                document.getElementById('freeMonthlyRequests').value = config.free_monthly_requests || '50';
                document.getElementById('billingEnforcement').value = config.billing_enforcement_enabled || 'false';
            }
        }

        document.getElementById('configForm').addEventListener('submit', async (e) => {
            e.preventDefault();
            const body = {
                free_max_connectors: document.getElementById('freeMaxConnectors').value,
                free_monthly_requests: document.getElementById('freeMonthlyRequests').value,
                billing_enforcement_enabled: document.getElementById('billingEnforcement').value
            };
            try {
                const resp = await fetch('/api/v1/admin/config', {
                    method: 'POST',
                    headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify(body)
                });
                const data = await resp.json();
                if (data.code === 0) {
                    document.getElementById('configSuccess').textContent = '配置已保存';
                    document.getElementById('configSuccess').classList.remove('hidden');
                    setTimeout(() => document.getElementById('configSuccess').classList.add('hidden'), 3000);
                } else {
                    document.getElementById('configError').textContent = data.message;
                    document.getElementById('configError').classList.remove('hidden');
                }
            } catch (err) {
                document.getElementById('configError').textContent = '保存失败';
                document.getElementById('configError').classList.remove('hidden');
            }
        });
    </script>
</body>
</html>
`
