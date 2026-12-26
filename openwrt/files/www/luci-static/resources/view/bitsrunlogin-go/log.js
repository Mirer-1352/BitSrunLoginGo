/* SPDX-License-Identifier: GPL-3.0-only
 * Based on the ImmortalWrt BitSrunLogin-Go log view.
 * Copyright (C) 2022 ImmortalWrt.org
 */

'use strict';
'require fs';
'require poll';
'require view';

const zh = /^zh/i.test(document.documentElement.lang || L.env.lang || '');
const path = '/var/run/bitsrunlogin-go/bitsrunlogin-go.log';

return view.extend({
	render() {
		const output = E('pre', {
			'style': 'max-height:65vh;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere'
		});
		const refresh = () => fs.read_direct(path, 'text').then(data => {
			const atEnd = output.scrollHeight - output.scrollTop - output.clientHeight < 16;
			const log = data.trim() || (zh ? '暂无日志。' : _('Log is clean.'));
			if (output.textContent !== log) {
				output.textContent = log;
				if (atEnd)
					output.scrollTop = output.scrollHeight;
			}
		}).catch(err => {
			output.textContent = String(err).includes('NotFoundError')
				? (zh ? '暂无日志，请检查服务是否已启用。' : _('Log file does not exist.'))
				: (zh ? '无法读取日志。' : _('Unable to read the log.'));
		});
		poll.add(refresh);
		return E('div', { 'class': 'cbi-section' }, [
			E('h3', zh ? '深澜登录器运行日志' : _('BitSrunLogin-Go log')),
			E('p', zh ? '日志自动刷新。调试日志可能包含认证信息，请勿直接公开。'
				: _('The log refreshes automatically. Do not publish debug logs containing authentication data.')),
			output
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
