/* SPDX-License-Identifier: GPL-3.0-only
 *
 * Copyright (C) 2022 ImmortalWrt.org
 * Modified for per-device connectivity monitoring, 2026-12-26.
 */

'use strict';
'require form';
'require poll';
'require rpc';
'require uci';
'require view';

// Keep the settings usable on Chinese firmware without a separate i18n package.
const zh = /^zh/i.test(document.documentElement.lang || L.env.lang || '');
function label(en, cn) {
	return zh ? cn : _(en);
}

function validateProbe(sectionId, value) {
	if (!value)
		return true;
	if (/^(?:0|[1-9]\d{0,2})(?:\.(?:0|[1-9]\d{0,2})){3}$/.test(value)) {
		const parts = value.split('.').map(Number);
		if (parts.every(n => n <= 255) && (parts[0] < 224 || parts[0] >= 240) &&
		    value !== '0.0.0.0' && value !== '255.255.255.255')
			return true;
	}
	if (/^https?:\/\/[^/\s?#@]+([/?][^\s#]*)?$/i.test(value)) {
		try {
			const url = new URL(value);
			if (url.hostname && !url.username && !url.password && url.port !== '0')
				return true;
		} catch (e) { }
	}
	return label('Use an IPv4 address or an HTTP(S) URL without credentials.', '请填写 IPv4 地址或不含账号密码的 HTTP(S) 地址。');
}

function addPolicy(section, override) {
	const inherit = label('Inherit', '继承全局设置');
	const integer = (key, title, hint, placeholder, range) => {
		const opt = section.option(form.Value, key, title, override ? null : hint);
		opt.datatype = 'and(uinteger,' + range + ')';
		opt.placeholder = override ? inherit : placeholder;
		return opt;
	};

	const online = integer('duration', label('Online interval (s)', '在线检查间隔（秒）'),
		label('Time between checks on a healthy link.', '线路正常时，两次检查之间的等待时间。'),
		'3600', 'range(1,2147483647)');
	if (!override) {
		online.default = '3600';
		online.rmempty = false;
	}

	const offline = integer('offline_duration', label('Offline interval (s)', '离线检查间隔（秒）'),
		label('Used during outages and recovery. Leave empty or set to 0 to reuse the online interval.',
			'断线、确认故障和恢复期间使用。全局留空或填 0 时沿用在线间隔。'),
		label('Same as online', '同在线间隔'), 'range(0,2147483647)');

	const target = section.option(form.Value, 'probe_address', label('Probe address', '连通性探测地址'),
		override ? null : label('IPv4 for ping or an HTTP(S) URL. Leave empty to query the login server directly.',
			'填 IPv4 地址使用 Ping，填 HTTP(S) 地址检查响应码。全局留空时直接查询深澜登录状态。'));
	target.placeholder = override ? inherit : 'IPv4 / https://…';
	target.validate = validateProbe;

	const status = integer('probe_status', label('Expected HTTP status', '预期 HTTP 状态码'),
		label('Only for HTTP(S). Redirects are not followed. The default is 204.',
			'仅用于 HTTP(S)，默认 204，不跟随跳转。请选用稳定返回指定状态码的地址。'),
		'204', 'range(200,299)');
	const down = integer('down', label('Failure threshold', '连续失败次数'),
		label('Probe failures before checking the portal. Default 1.', '连续探测失败达到该次数后才检查深澜登录状态，默认 1 次。'),
		'1', 'range(1,2147483647)');
	const up = integer('up', label('Recovery threshold', '连续成功次数'),
		label('Probe successes before switching to the online interval. Default 1.', '连续探测成功达到该次数后切回在线间隔，默认 1 次。'),
		'1', 'range(1,2147483647)');
	if (override) {
		status.modalonly = down.modalonly = up.modalonly = true;
		for (const opt of [online, offline, target]) {
			const text = opt.textvalue;
			opt.textvalue = function(sectionId) {
				const value = text.call(this, sectionId);
				return !value || (opt === offline && value === '0') ? E('em', inherit) : value;
			};
		}
	}
}

const callServiceList = rpc.declare({
	object: 'service',
	method: 'list',
	params: ['name'],
	expect: { '': {} }
});

function getServiceStatus() {
	return L.resolveDefault(callServiceList('bitsrunlogin-go'), {}).then(function(res) {
		let isRunning = false;
		try {
			isRunning = res['bitsrunlogin-go']['instances']['instance1']['running'];
		} catch (e) { }
		return isRunning;
	});
}

function renderStatus(isRunning) {
	const state = isRunning ? label('RUNNING', '运行中') : label('NOT RUNNING', '未运行');
	return E('strong', { 'style': isRunning ? 'color:green' : 'color:red' },
		label('BitSrunLogin-Go', '深澜登录器') + ' ' + state);
}

return view.extend({
	// GridSection saves its edits in the modal. Both maps share the UCI cursor,
	// so only the main form has pending inputs when the footer is used.
	handleSave() {
		return this.globalMap.save();
	},

	render() {
		let m, s, o;

		m = new form.Map('bitsrunlogin-go', label('BitSrunLogin-Go', '深澜登录器'),
			label('Bit Srun auto login tool.', '深澜校园网自动登录与多网卡连通性检测。'));
		this.globalMap = m;

		s = m.section(form.TypedSection);
		s.anonymous = true;
		poll.add(function() {
			return getServiceStatus().then(function(res) {
				const status = document.getElementById('service_status');
				if (status)
					status.replaceChildren(renderStatus(res));
			});
		});
		s.render = function() {
			return E('div', { class: 'cbi-section', id: 'status_bar' }, [
				E('p', { id: 'service_status' }, label('Collecting data...', '正在读取服务状态…'))
			]);
		}

		s = m.section(form.NamedSection, 'config', 'bitsrunlogin-go');

		o = s.option(form.Flag, 'enabled', label('Enable', '启用'));
		o.default = o.disabled;
		o.rmempty = false;

		o = s.option(form.Value, 'domain', label('Login address', '登录地址'));
		o.datatype = 'host';
		o.rmempty = false;

		o = s.option(form.Value, 'usertype', label('ISP type', '运营商后缀'),
			label('Leave empty if the username already includes its suffix.', '账号已包含后缀或无需后缀时留空。'));
		o.value('', label('No suffix', '不添加后缀'));
		o.value('cmcc', label('China Mobile (cmcc)', '中国移动（cmcc）'));
		o.value('ctcc', label('China Telecom (ctcc)', '中国电信（ctcc）'));
		o.value('cucc', label('China Unicom (cucc)', '中国联通（cucc）'));

		o = s.option(form.Value, 'username', label('Username', '账号'));
		o.rmempty = false;

		o = s.option(form.Value, 'password', label('Password', '密码'));
		o.password = true;
		o.rmempty = false;

		o = s.option(form.Flag, 'auto_acid', label('Auto detect AC_ID', '自动获取 AC_ID'),
			label('Use the configured AC_ID below if detection fails.', '自动获取失败时使用下方的 AC_ID。'));
		o.default = o.enabled;
		o.rmempty = false;

		o = s.option(form.Value, 'acid', _('AC_ID'),
			label('Use the AC_ID of your campus login page.', '请填写校园网登录页面所用的 AC_ID。'));
		o.datatype = 'uinteger';
		o.default = '5';
		o.rmempty = false;

		o = s.option(form.Flag, 'dual_stack', label('Enable dual stack', '启用双栈认证'));
		o.default = o.disabled;
		o.rmempty = false;

		o = s.option(form.Flag, 'enable_https', label('Enable HTTPS', '使用 HTTPS 登录'));
		o.default = o.disabled;
		o.rmempty = false;

		o = s.option(form.Flag, 'skip_cert_verify', label('Skip certificate check', '跳过登录服务器证书校验'));
		o.default = o.disabled;
		o.depends('enable_https', '1');
		o.rmempty = false;

		o = s.option(form.Value, 'timeout', label('Timeout (s)', '单次超时（秒）'),
			label('Timeout for a single request or ping.', '单次请求或 Ping 最长等待时间。'));
		o.datatype = 'and(uinteger,range(1,2147483647))';
		o.default = '5';
		o.rmempty = false;

		addPolicy(s, false);

		o = s.option(form.Value, 'interfaces', label('Interface name', '网卡名称'),
			label('Device name pattern, e.g. ^eth0[.][23]$. Leave empty to use the default route.',
				'填写设备名正则，例如 ^eth0[.][23]$ 匹配 eth0.2 和 eth0.3。留空使用默认出口。'));

		o = s.option(form.Value, 'interfaces_interval', label('Interface spacing (s)', '网卡切换间隔（秒）'),
			label('Minimum spacing between check starts on different interfaces.', '不同网卡开始检查的最小间隔，填 0 可并行检查。'));
		o.datatype = 'and(uinteger,range(0,2147483647))';
		o.placeholder = '0';

		o = s.option(form.Flag, 'debug', label('Debug mode', '调试日志'),
			label('Debug logs may include authentication data.', '调试日志可能包含认证信息，排查完成后建议关闭。'));
		o.default = o.disabled;
		o.rmempty = false;

		// Saving a LuCI grid modal reloads its parent map. Keep unsaved global
		// settings in a separate map so editing a device cannot discard them.
		const lines = new form.Map('bitsrunlogin-go');
		s = lines.section(form.GridSection, 'line', label('Per-device overrides', '按网卡覆盖探测设置'),
			label('Only devices matched by the interface pattern above are monitored. Leave settings empty to inherit.',
				'仅对上方网卡正则已经匹配的设备生效。网卡名要精确填写，其他选项留空则继承全局设置。'));
		s.addremove = true;
		s.anonymous = true;
		s.modaltitle = label('Device probe settings', '网卡探测设置');
		o = s.option(form.Value, 'device', label('Device name', '网卡名'));
		o.rmempty = false;
		o.placeholder = 'eth0.2';
		o.validate = function(sectionId, value) {
			if (!/^[A-Za-z0-9_.-]{1,15}$/.test(value))
				return label('Enter a device name, e.g. eth0.2.', '请填写实际网卡名，如 eth0.2。');
			const key = value.replace(/[.-]/g, '_');
			for (const other of uci.sections('bitsrunlogin-go', 'line')) {
				if (other['.name'] !== sectionId && other.device && other.device.replace(/[.-]/g, '_') === key)
					return label('Conflicting device name.', '网卡名重复或与其他网卡名冲突。');
			}
			return true;
		};
		addPolicy(s, true);

		return Promise.all([m.render(), lines.render()]).then(([main, grid]) => {
			grid.id = 'cbi-bitsrunlogin-go-overrides';
			return E([], [main, grid]);
		});
	}
});
