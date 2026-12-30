const storageKey = 'adx_ui_language';
const chinese = /[\u3400-\u9fff]/;
let dictionary = null;
let fragments = null;
let observer;
let loading;
let activeLocale;
const originals = new WeakMap();
const overrides = {
  '结算汇率待出账':'Rate pending billing',
  '手动录入，未记录取价日':'Manual rate, date not recorded',
  '结算汇率':'Settlement rate',
  "报表流水为同步或导入的预估收入。月结核减以账单中心的付款单为准。":"Reported revenue is an estimate. Monthly deductions follow the payment statement in Billing.",
  "收入和 eCPM 均已按生效日分成，流量指标保留原值。最终应付以已下发账单为准。":"Revenue and eCPM reflect your share on each date. Traffic counts stay unchanged. Issued bills determine the final amount.",
  "分摊参考 eCPM 按账号和月份的付款单核减率计算。Google 未提供域名实扣额，缺少付款单时不计算。":"Allocated eCPM uses each account’s monthly statement rate. It requires complete statements and does not measure site-level deductions.",
  "报表预估流水":"Estimated revenue",
  "报表流水":"Reported revenue",
  "分成后预估收入":"Estimated net revenue",
  "分成后 eCPM":"Net eCPM",
  "分摊参考 eCPM":"Allocated eCPM",
  "上游预估应付":"Est. upstream",
  "预估平台留存":"Est. retained",
  "渠道预估应付":"Est. payout",
  "有回退":"Decrease",
  "无展示":"No impressions",
  "部分缺单":"Partial statements",
  "无法匹配账号":"Unmatched account",
  "混合来源":"Mixed sources",
  "快照对比":"Compare snapshots",
  "快照回退":"Snapshot decrease",
  "测算":"Estimates",
  "显示列组":"Column group",
  "导出包含全部已选列":"Exports include all selected columns",
  "逗号分隔域名":"Domains, comma separated",
  "按账号核对月报和付款单，再按渠道分成结算":"Reconcile monthly reports and statements by account before channel settlement.",
  "账号对账":"Accounts",
  "域名明细":"Sites",
  "渠道下发":"Issue bills",
  "快照与调账":"Snapshots and adjustments",
  "本月链接":"Current sites",
  "已录付款单":"Statements entered",
  "编辑核减":"Edit",
  "账单流水":"Bill revenue",
  "月报快照":"Source",
  "查看月报域名":"View sites",
  "付款单减账单":"Statement less bill",
  "核减额及比例":"Deduction and rate",
  "无月报快照":"No snapshot",
  "无付款单记录":"No statement",
  "查看核减前":"Before deductions",
  "查看核减后":"After deductions",
  "GAM 账户 · 币种":"Account · Currency",
  "GAM 月报原始快照":"Original GAM monthly report",
  "按原始月报的非零收入记录汇总，包含未分配域名。后续复查、月结核减及渠道分成均未计入。":"Nonzero source revenue includes unassigned sites. It excludes later revisions, deductions and revenue sharing.",
  "月报合计":"Report total",
  "月报收入（USD）":"Reported USD",
  "未识别域名":"Unknown site",
  "月报快照读取失败，请重新打开":"Could not load the source. Reopen to retry.",
  "分摊后应付":"Allocated payout",
  "日表快照变动":"Daily changes",
  "分摊后渠道应付":"Allocated payout",
  "核减前渠道应付":"Before deductions",
  "各域名应付按所属账号的付款单净额和分成权重分摊，不含跨月调整。":"Site payouts use the account’s net statement amount and share weights. Cross-month adjustments are separate.",
  "快照变动按美元显示。":"Snapshot changes are in USD.",
  "分成后结算金额":"Your settlement",
  "数据报告为分成后预估收入。账单按下发时的结算金额显示，已计入适用的月结核减和跨月调整。":"Reports estimate your share. Issued bills include applicable monthly deductions and adjustments.",
  "付款单由运营按账号和账期录入。2–9 日核减仅供参考，结算只扣整月核减一次。":"Enter statements by account and month. Days 2–9 are for reference. Apply the monthly deduction once.",
  "历史账期已锁定，缺少付款单。保留已下发金额，不推算核减。":"This period is locked with missing statements. Issued amounts remain unchanged.",
  "请按付款单原币录入，核减额填正数。确认没有核减时填 0，未出账请暂缓录入。":"Use the statement currency. Enter deductions as positive amounts or zero if confirmed. Wait for the statement before entering values.",
  "整月核减不能超过付款单收入":"The monthly deduction exceeds the statement revenue.",
  "查看快照":"View snapshots",
  "筛选数据日":"Filter report date",
  "首次留存":"First saved",
  "有效流水":"Effective",
  "较 T+1":"Change vs T+1",
  "最近观测":"Last observed",
  "各节点取账号当地当天最后一次成功快照，缺失留空。较 T+1 仅比较有效快照，关账后观测不改原账。":"Each checkpoint uses the last successful account-local pull that day. Gaps stay blank. Later observations do not change a closed period.",
  "此表对比首次留存和有效流水。点击“查看快照”按数据日核对 T+1、T+3、T+7、T+15 和 T+30。月结核减以付款单为准。":"Compare the first saved and effective values. Open snapshots for T+1, T+3, T+7, T+15 and T+30. Use the statement for monthly deductions.",
  "此处列出本月链接，结算以付款单核减和渠道分成结果为准。":"Current sites. Settlement reflects statement deductions and revenue shares.",
  '删除待复核申请？':'Delete application awaiting review?',
  '确认后会删除注册账号和渠道方已提交的合同签名，并退出已有登录。该邮箱可以重新注册。':'This deletes the registration account and the submitted channel signature and ends current sessions. The email address can be used to register again.',
  '申请状态已变化，列表已刷新。':'The application status changed. The list has been refreshed.',
  '渠道申请已删除':'Channel application deleted',
  '批量分配':'Bulk assignment',
  '批量输入域名':'Enter domains in bulk',
  '每行一个域名或网址，支持逗号分隔。':'Enter one domain or URL per line. Commas are also accepted.',
  '粘贴主域名或子域名':'Paste domains or subdomains',
  '匹配并加入所选':'Match and add to selection',
  '未找到':'No match',
  '有多个 GAM 账号，请在上方搜索后选择':'Listed under multiple GAM accounts. Search above to choose.',
  '已达到 50 条上限':'The 50-link limit has been reached',
  '只读预览':'Read-only preview',
  '渠道后台只读预览':'Read-only publisher preview',
  '返回渠道管理':'Back to channel management',
  '请先登录运营后台，再打开只读预览。':'Sign in to the operations workspace to open the preview.',
  '该渠道当前无法预览，请返回渠道管理。':'This channel cannot be previewed. Return to channel management.',
  '渠道后台预览加载失败，请刷新页面。':'Unable to load the publisher preview. Refresh the page to try again.',
  '签署表单仅供渠道本人填写。':'The signing form is available to the channel account holder.',
  '每日收入趋势':'Daily revenue trend',
  '每日指标对比':'Daily metric comparison',
  '图表统计区间':'Chart date range',
  '柱状图指标':'Bar chart metric',
  '广告覆盖率':'Ad coverage',
  '已覆盖请求':'Covered requests',
  '未覆盖请求':'Uncovered requests',
  '总请求量':'Total requests',
  '所选区间暂无覆盖率数据':'No coverage data for the selected dates',
  '所选区间暂无数据':'No data for the selected dates',
  '申请时间（北京时间）':'Application time (Beijing)',
  '可搜索并多选，每次最多分配 50 个链接。':'Search and select up to 50 links at a time.',
  '保存后，所选域名在对应 GAM 账号下的历史报表和回退记录对目标渠道可见。':'Saving gives the destination channel access to historical reports and rollback records for the selected domains in their respective GAM accounts.',
  '删除待签署申请？':'Delete unsigned application?',
  '删除申请':'Delete application',
  '确认后会删除此注册账号并退出已有登录。该邮箱可以重新注册。':'This deletes the account and ends its current sessions. The email address can be used to register again.',
  '申请已签署或已移除，列表已刷新。':'The application was signed or removed. The list has been refreshed.',
  '待签署申请已删除':'Unsigned application deleted',
  '请求量':'Requests','点击量':'Clicks',
  '每日流量趋势':'Daily traffic trend','每日投放质量趋势':'Daily delivery quality trend',
  '流量指标':'Traffic metric','质量指标':'Quality metric',
  '图表跟随顶部日期筛选；匹配率＝匹配请求 ÷ 请求量，点击率＝点击量 ÷ 展示量。eCPM 按当前可见收入计算，每千次展示的收入以 USD 计。缺失日期不补零；当天数据尚未完整。':'Charts follow the selected date range. Match rate = matched requests / requests; CTR = clicks / impressions. eCPM uses the revenue visible to your account, in USD per thousand impressions. Missing dates are not filled with zero; today is incomplete.',
  '授权代表手写签名':'Authorized representative signature','待签署':'Awaiting signature',
  '运营工作台':'Operations workspace','渠道主体 / 联系方式':'Publisher / contact',
  '渠道 / 联系方式':'Channel / contact','账号 / 渠道':'Account / channel','统计日期':'Reporting date',
  '域名 / 账号':'Domain / account','对比区间':'Comparison period','收益对比':'Revenue comparison','流量变化':'Traffic change',
  '通知状态':'Notification status','最早确认下修日':'Earliest confirmed rollback date','轮换 API 密钥':'Rotate API key',
  'API 已配置':'API configured','API 未生成':'API not generated','待开通渠道':'Pending channel approval',
  '审核开通后，点击该行的“分配链接”选择对应网站。':'After approval, use Assign website on the same row to select websites.',
  '确认重置':'Reset password','删除渠道':'Delete channel','渠道已删除':'Channel deleted','输入新密码':'Enter a new password',
  '删除后该渠道将从列表移除，登录和 API 访问立即停用。历史报表与已签合同保留。':'The channel will be removed from the list and its sign-in and API access revoked. Historical reports and signed agreements will be retained.',
  '此渠道仍关联 GAM 账号，请先将账号转移到其他渠道后删除':'Transfer the linked GAM accounts to another channel before deleting this channel.',
  'GAM 已确认网站':'Site verified in GAM','GAM 仅查到上级网站':'Only the parent site was found in GAM',
  '链接已保存，GAM 同步未确认':'Link saved. GAM sync could not be confirmed.',
  '同步 GAM':'Sync to GAM','保存并同步 GAM':'Save and sync to GAM',
  '新增链接会同步到所选账号的 GAM Sites。':'New links are synchronized to GAM Sites in the selected account.',
  '分配链接':'Assign website','已分配网站':'Assigned websites','网站域名':'Website domain','当前归属':'Current channel','搜索网站域名':'Search by domain',
  '网站与 GAM 账号':'Website and GAM account','搜索域名或 GAM 账号':'Search domain or GAM account','网站广告授权 TXT':'Ad authorization TXT',
  '保存分配':'Save assignment','网站分配已保存':'Website assignment saved','没有匹配的网站':'No matching websites','待录入':'Not entered',
  '粘贴对应账号的 TXT，每行一条':'Paste the account’s TXT entries, one per line','渠道管理分配':'Channel assignment',
  '保存后，所选域名在此 GAM 账号下的历史报表和回退记录对目标渠道可见。':'Saving grants the selected channel access to historical reports and rollback records for this domain on this GAM account.',
  '姓名':'Name',
  '密码（至少 10 位）':'Password (at least 10 characters)',
  '创建账号并进入合同管理':'Create account',
  '只需填写以下四项即可注册。登录后在合同管理完善资料和签署，网站将在后台关联。':'Enter these four details to register. After signing in, complete and sign the agreement in Contract Management. Your websites will be linked later.',
  '完成合同签署及审核前，账号仅可访问合同管理，不开放业务数据。':'Until the agreement is signed and approved, your account can access Contract Management only.',
  '登录后可在合同管理完善资料并签署；审核通过并关联数据后开放。':'Complete your details and sign the agreement in Contract Management. Data access opens after approval and assignment.',
  '合作协议':'Cooperation Agreement',
  '渠道方签署':'Channel signature',
  '签署合同并提交审核':'Sign agreement and submit for review',
  '下载双方签署 PDF':'Download signed PDF',
  '邮箱验证':'Email verification',
  '注册国家/地区':'Country or region of registration',
  '登录邮箱':'Email address',
};

export function getLocale() {
  try { return localStorage.getItem(storageKey) === 'en' ? 'en' : 'zh'; }
  catch { return 'zh'; }
}

export async function setLocale(locale) {
  if (locale !== 'zh' && locale !== 'en') return;
  try { localStorage.setItem(storageKey, locale); } catch { /* Storage may be unavailable. */ }
  await startI18n();
  window.dispatchEvent(new Event('adx:locale'));
}

function translate(value) {
  if (activeLocale !== 'en' || !dictionary || !chinese.test(value)) return value;
  if (dictionary[value]) return dictionary[value];
  const trimmed = value.trim();
  if (dictionary[trimmed]) return value.replace(trimmed, dictionary[trimmed]);
  return value.replace(fragments, match => dictionary[match] || match);
}

function excluded(element) {
  return element?.closest?.('.agreement-document,.language-switcher,.language-menu,.channel-txt,pre,code,script,style,textarea');
}

function translateNode(node) {
  if (node.nodeType === Node.TEXT_NODE) {
    if (excluded(node.parentElement)) return;
    const value = node.nodeValue || '';
    const previous = originals.get(node);
    const source = previous?.rendered === value ? previous.source : value;
    const translated = translate(source);
    originals.set(node, { source, rendered:translated });
    if (translated !== node.nodeValue) node.nodeValue = translated;
    return;
  }
  if (node.nodeType !== Node.ELEMENT_NODE || excluded(node)) return;
  for (const attribute of ['placeholder', 'title', 'aria-label']) {
    const value = node.getAttribute(attribute);
    if (value) {
      const values = originals.get(node) || {};
      const previous = values[attribute];
      const source = previous?.rendered === value ? previous.source : value;
      const translated = translate(source);
      values[attribute] = { source, rendered:translated };
      originals.set(node, values);
      if (translated !== value) node.setAttribute(attribute, translated);
    }
  }
  for (const child of node.childNodes) translateNode(child);
}

export async function startI18n() {
  if (getLocale() === 'en' && !dictionary) {
    loading ||= import('./locales/en.js');
    const { default: english } = await loading;
    dictionary = { ...english, ...overrides };
    const escapeRegex = value => value.replace(/[|\\{}()[\]^$+*?.]/g, '\\$&');
    fragments = new RegExp(Object.keys(dictionary).filter(key => chinese.test(key))
      .sort((a,b) => b.length - a.length).map(escapeRegex).join('|'), 'g');
  }
  const previousLocale = activeLocale;
  activeLocale = getLocale();
  document.documentElement.lang = activeLocale === 'en' ? 'en' : 'zh-CN';
  observer?.disconnect();
  if (activeLocale === 'en' || previousLocale === 'en') translateNode(document.body);
  document.getElementById('boot-language-label')?.replaceChildren(activeLocale === 'en' ? 'EN' : '中文');
  const menu = document.getElementById('boot-language-menu');
  if (menu) menu.hidden = true;
  document.title = activeLocale === 'en' ? 'AdX Channel Management' : 'AdX 渠道管理';
  if (activeLocale !== 'en') return;
  const pending = new Set();
  let scheduled = false;
  const flush = () => {
    scheduled = false;
    if (activeLocale === 'en') {
      for (const node of pending) {
        // A newly inserted parent already covers its children.
        if (node.isConnected && !pending.has(node.parentNode)) translateNode(node);
      }
    }
    pending.clear();
  };
  observer = new MutationObserver(records => {
    for (const record of records) {
      if (record.type === 'childList') for (const node of record.addedNodes) pending.add(node);
      else pending.add(record.target);
    }
    if (!scheduled && pending.size) { scheduled = true; queueMicrotask(flush); }
  });
  observer.observe(document.documentElement, { subtree:true, childList:true, characterData:true, attributes:true, attributeFilter:['placeholder','title','aria-label'] });

}
