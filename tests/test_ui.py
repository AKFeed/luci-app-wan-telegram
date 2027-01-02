"""Offline Chromium checks. Requires Python Playwright and its Chromium browser."""
from playwright.sync_api import sync_playwright
from pathlib import Path
import sys
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/"tools"))
from package import filedata

HARNESS = r"""
async source => {
    const E=(tag,attr={},children=[])=>{
        const el=document.createElement(tag);
        for (const [k,v] of Object.entries(attr))
            if (typeof v==='function') el.addEventListener(k,v);
            else el.setAttribute(k,v);
        el.append(...(Array.isArray(children)?children:[children]));
        return el;
    };
    const state={ok:true, label:'Lab', language:'ru',alert_language:'ru', configured:true, enabled:true, backup:true, startup:true,
        vpn_installed:true, updates:{version:'3.0.0-r1',auto:false,busy:false,info:{}},direct:false, scan_hours:'3',pool:{checked:1700000000,next:1700010840,candidates:24,running:false,scan:{state:'ok'},
        nodes:['🇷🇺Moscow','🇳🇱 <b>label</b>','🇩🇪Germany-3','Example 3','🇨🇳Beijing','🇸🇪Sweden'].map((name,i)=>({name,ms:95+i,hits:3,
            stability:['high','medium','low'][i%3],
            samples:i===5?[0,94,105,98,100,560]:[93+i,95+i,97+i]}))},
        live:{wan:'online',primary:{speed:1000},standby:{speed:100},events:[]},monitored:true, policy:'wan', reserve:'online', delay:'300', reserve_delay:'300', channels:'auto', queued:0};
    window.calls=[];
    const rpc={declare:({method,params})=>async (...args)=>{
        calls.push(method);
        if (method==='status') return {...state};
        if (method==='clear_history'||method==='trim_history') {
            if (window.rejectClear) return {error:'io'};
            state.live={...state.live,events:method==='trim_history'?state.live.events.slice(0,6):[]};
            return {ok:true};
        }
        if (method==='alert_language') {
            if(window.rejectAlerts) return {error:'io'};
            state.alert_language=args[0];
            return {ok:true,language:args[0]};
        }
        if (method==='language') {
            state.language=args[0];
            return {ok:true,language:args[0]};
        }
        if (method==='save') {
            if (window.rejectSave) return {error:'busy'};
            params.forEach((k,i)=>{if(!['token','chat'].includes(k)) state[k]=k==="network"?JSON.parse(args[i]):args[i]});
            state.pool.next=state.scan_hours==='0'?0:state.pool.checked+Number(state.scan_hours)*3600+40;
            return {ok:true,status:{...state}};
        }
        if (method==='update') {
            if(args[0]==='enable'||args[0]==='disable'){
                state.updates.auto=args[0]==='enable';
                return {ok:true,updates:{...state.updates}};
            }
            if(args[0]==='install'||args[0]==='remove')state.vpn_installed=args[0]==='install';
            state.updates={...state.updates,busy:false,available:args[0]==='check',info:{latest:'3.0.1-r1',result:'available'}};
            return {ok:true};
        }
        if (method==='rescan') return {ok:true};
        if (method==='check') return {ok:true,route:state.direct?'direct':state.backup?'backup':'tachyon',code:200};
        if (method==='test') return {ok:true,route:'tachyon',code:200,status:{...state}};
        throw Error(method);
    }};
    const view=new Function('view','rpc','E','location',source)({extend:v=>v},rpc,E,{protocol:'https:'});
    document.body.replaceChildren(view.render(await view.load()));
}
"""

def test_clear(page):
    page.set_default_timeout(5000)
    page.route("**/*",lambda req:req.abort())
    for lang,label,width in [('ru','Очистить',320),('en','Clear',1366)]:
        page.set_viewport_size(dict(width=width,height=890))
        case=HARNESS.replace("language:'ru'",f"language:'{lang}'").replace('queued:0','queued:2')
        case=case.replace('events:[]',"""events:Array.from({length:8},(_,i)=>({kind:'sent',text:'Notice '+i,time:1700000000-i,up:42-i,route:'direct'}))""",1)
        page.evaluate(case,filedata('wan-telegram.js').decode())
        clear=page.locator('.wp-history .wp-clear')
        assert clear.inner_text()==label and clear.is_enabled()
        assert page.locator('#tgwan').evaluate("e=>e.scrollWidth<=e.clientWidth")
        page.locator('.wp-more').click()
        page.locator('.wp-event').last.click()
        dialog=page.locator('.wp-clear-dialog')
        keep=dialog.locator('#tg-keep-recent')
        confirm=dialog.locator('.wp-confirm')
        effect=dialog.locator('[aria-live]')
        clear.click()
        assert keep.is_checked() and confirm.is_enabled()
        assert ('2 из 8' if lang=='ru' else '2 of 8') in effect.inner_text()
        assert dialog.evaluate('e=>e.scrollWidth<=e.clientWidth')
        keep.uncheck()
        assert confirm.inner_text()==('Удалить всё' if lang=='ru' else 'Delete all')
        dialog.locator('.wp-cancel').click()
        assert not dialog.is_visible()
        clear.click()
        assert keep.is_checked()
        page.keyboard.press('Escape')
        assert not dialog.is_visible()
        assert page.evaluate('calls')==['status'] and page.locator('.wp-event').count()==8
        page.evaluate('window.rejectClear=true')
        clear.click()
        confirm.click()
        assert page.locator('.feedback.bad').is_visible() and clear.is_enabled()
        assert page.locator('.wp-event').count()==8
        page.evaluate('window.rejectClear=false')
        clear.click()
        confirm.click()
        assert page.locator('.feedback.good').is_visible() and clear.is_enabled()
        assert page.locator('.wp-event').count()==6
        assert page.locator('.wp-sender').inner_text()=='Notice 0'
        page.locator('.wp-event').last.click()
        assert page.locator('.wp-sender').inner_text()=='Notice 5'
        clear.click()
        assert keep.is_checked() and confirm.is_disabled()
        keep.uncheck()
        assert confirm.is_enabled() and ('6 из 6' if lang=='ru' else '6 of 6') in effect.inner_text()
        confirm.click()
        assert page.locator('.feedback.good').is_visible() and clear.is_disabled()
        assert page.locator('.wp-event,.wp-message,.wp-more').count()==0
        assert page.locator('.wp-list .sub').is_visible()
        assert '2' in page.locator('.wp-preview').inner_text()
        page.locator('.tools button.square').click()
        assert clear.is_disabled() and page.locator('.wp-event').count()==0
        assert page.evaluate('calls')==['status','trim_history','trim_history','status','clear_history','status','status']
    print('PASS both history modes, RU/EN, cancel, Escape, error, newest six, refresh and queue')

def test_polling(page):
    page.set_default_timeout(5000)
    page.route("**/*",lambda req:req.abort())
    view=filedata('wan-telegram.js').decode()
    harness=HARNESS.replace('window.calls=[];',"""window.calls=[];
        window.sample=state;
        window.timers=new Map();
        let next=0;
        window.setTimeout=(fn,ms)=>{timers.set(++next,{fn,ms});return next;};
        window.clearTimeout=id=>timers.delete(id);
        window.tick=async ms=>{
            const jobs=[...timers].filter(([,v])=>v.ms===ms);
            if(jobs.length!==1)throw Error('timers '+jobs.length);
            const [id,job]=jobs[0];
            timers.delete(id);
            await job.fn();
        };""").replace("return {...state};","return structuredClone(state);")
    page.evaluate(harness,view)
    page.evaluate("""async()=>{
        const card=document.querySelector('.wp-stat'), row=document.querySelector('.tg-node');
        await tick(30000);
        if(!card.isConnected||!row.isConnected)throw Error('unchanged DOM replaced');
        sample.pool.running=true;
        sample.pool.scan.state='running';
        await tick(30000);
        const n=calls.length;
        await tick(30000);
        if(calls.length!==n)throw Error('double polling');
        Object.defineProperty(document,'hidden',{value:true, configurable:true});
        await tick(4000);
        if(calls.length!==n)throw Error('hidden tab polled');
        delete document.hidden;
        await tick(4000);
        if(!row.isConnected||calls.length!==n+1)throw Error('progress replaced server rows');
        sample.policy='wan2';
        sample.pool.running=false;
        sample.pool.scan.state='ok';
        sample.pool.nodes[0].ms=234;
        await tick(4000);
        if(card.isConnected||row.isConnected||document.querySelector('.wp-ms').textContent!=='234 мс')
            throw Error('missed status update');
        if([...timers.values()].some(t=>t.ms===4000))throw Error('scan timer leaked');
    }""")
    conditional=harness.replace("if (method==='status') return structuredClone(state);","""
        if(method==='status') return structuredClone({...state,revision:'initial'});
        if(method==='poll'){
            if(window.pollError)throw Error('old backend');
            if(args[0]===state.revision)return {ok:true,unchanged:true};
            return structuredClone(state);
        }""")
    page.evaluate(conditional,view)
    page.evaluate("""async()=>{
        sample.revision='initial';
        const card=document.querySelector('.wp-stat'), row=document.querySelector('.tg-node');
        await tick(30000);
        if(calls.join(',')!=='status,poll'||!row.isConnected||!card.isConnected)throw Error('conditional refresh failed');
        sample.revision='new';
        sample.live.primary={speed:100,previous:1000};
        await tick(30000);
        if(card.isConnected||!row.isConnected||!document.querySelector('.wp-headline').textContent.includes('100'))throw Error('stale port');
        await tick(30000);
        if(calls.join(',')!=='status,poll,poll,poll')throw Error('poll count');
        window.pollError=true;
        await tick(30000);
        if(calls.slice(-2).join(',')!=='poll,status')throw Error('fallback');
    }""")
    page.close()
    print('PASS conditional status, invalidation and fallback')
    print('PASS polling, background tabs, node reuse, link and latency changes')

def test_intervals(page):
    page.set_default_timeout(5000)
    page.route("**/*",lambda req:req.abort())
    view=filedata('wan-telegram.js').decode()
    for lang,width in [('ru',320),('en',1366)]:
        page.set_viewport_size(dict(width=width,height=890))
        page.evaluate(HARNESS.replace("language:'ru'",f"language:'{lang}'"),view)
        page.locator('#tg-tab-1').click()
        interval=page.locator('#tg-scan-hours')
        hint=page.locator('#tg-next-scan')
        save=page.locator('button.primary')
        assert interval.input_value()=='3' and hint.is_visible() and save.is_disabled()
        assert ('Следующая' if lang=='ru' else 'Next scheduled') in hint.inner_text()
        assert interval.locator('option').count()==6
        interval.select_option('1')
        assert save.is_enabled() and page.locator('.scan-box button.secondary').is_disabled()
        page.locator('button.ghost').click()
        assert interval.input_value()=='3' and save.is_disabled()
        for value in ['1','6','12','24','0','3']:
            interval.select_option(value)
            assert page.locator('#tgwan').evaluate('e=>e.scrollWidth<=e.clientWidth')
            save.click()
            assert interval.input_value()==value and save.is_disabled()
            assert page.locator('.scan-box button.secondary').is_enabled()
            if value=='0':
                assert ('выключена' if lang=='ru' else 'off') in hint.inner_text()
        assert page.evaluate('calls')==['status']+['save']*6
        page.locator('.tools button.square').click()
        assert interval.input_value()=='3'
    page.evaluate(HARNESS.replace("scan_hours:'3',",""),view)
    page.locator('#tg-tab-1').click()
    assert page.locator('#tg-scan-hours').input_value()=='3'
    print('PASS server check intervals, RU/EN, legacy default, cancel, save and manual controls')

def test(page):
    page.set_default_timeout(5500)
    page.route("**/*",lambda req:req.abort())
    page.evaluate(HARNESS,filedata('wan-telegram.js').decode())
    save=page.locator('button.primary')
    reset=page.locator('button.ghost')
    assert page.locator('.wp-stat').count()==3
    assert page.locator('.wp-value').first.inner_text()=='1 Гбит/с'
    assert page.locator('.wp-hero').get_attribute('data-mood')=='normal'
    # LuCI Bootstrap paints a repeating divider across any element named .tabs.
    page.add_style_tag(content='.tabs{background:linear-gradient(transparent 28px,red 28px) left bottom/1px 29px}')
    assert page.locator('button.wp-tab').count()==3
    assert page.locator('.wp-tabs').evaluate("e=>getComputedStyle(e).backgroundImage==='none'")
    page.locator('.wp-summary .wp-link').click()
    assert page.locator('#tg-alerts').evaluate('e=>e.open')
    selected=page.locator('#tg-delay')
    standby=page.locator('#tg-loss')
    assert standby.input_value()=='300'
    assert selected.input_value()=='300' and save.is_disabled()
    for seconds in ['0','30','60','120','300','600','900']:
        selected.select_option(seconds)
        assert selected.input_value()==seconds and save.is_enabled()
        assert page.locator('.tools button:disabled').count()==3
        save.click()
        assert selected.input_value()==seconds and save.is_disabled()
        assert standby.input_value()=='300'
    for seconds in ['0','30','60','120','300','600','900']:
        standby.select_option(seconds)
        assert standby.input_value()==seconds and save.is_enabled()
        save.click()
        assert standby.input_value()==seconds and save.is_disabled()
        assert selected.input_value()=='900'
    assert page.evaluate('calls')==['status']+['save']*14
    standby.select_option('60')
    reset.click()
    assert standby.input_value()==selected.input_value()=='900'
    page.locator('#tg-mode').select_option('single')
    assert selected.is_disabled() and standby.is_disabled()
    reset.click()
    assert page.locator('#tg-mode').input_value()=='auto' and selected.is_enabled()
    page.locator('.setting .track').first.click()
    assert selected.is_disabled()
    assert page.locator('input[role=switch]:checked').count()==3
    reset.click()
    page.locator("#tg-tab-1").click()
    assert page.locator('.tg-node').count()==6
    assert page.locator('.node-name b').count()==0
    flags=page.locator('.node-flag')
    assert flags.all_text_contents()==['🇷🇺','🇳🇱','🇩🇪','🇨🇳','🇸🇪']
    assert flags.first.evaluate("e=>getComputedStyle(e).fontFamily.startsWith('WanPulseFlags')")
    names=page.locator('.node-name')
    assert names.nth(1).get_attribute('title')=='🇳🇱 <b>label</b>'
    assert names.nth(1).text_content()=='🇳🇱<b>label</b>'
    assert names.nth(3).text_content()=='Example 3'
    page.locator('.wp-sort').click()
    page.locator('.wp-sort').click()
    assert page.locator('.node-ms,.wp-theme,select#tg-language').count()==0
    assert page.locator('.wp-stability').all_inner_texts()==['Низкая','Средняя','Высокая']*2
    assert page.locator('.wp-attempt,.wp-samples:visible').count()==0
    rating=page.locator('.wp-stability').first
    rating.hover()
    tip=page.locator('.wp-samples:visible')
    assert 'Мин. 94 мс' in tip.inner_text() and 'Макс. 560 мс' in tip.inner_text()
    assert '5/6' in tip.inner_text() and tip.locator('circle').count()==5
    assert tip.locator('.wp-miss').count()==1 and tip.locator('.wp-cycle').count()==1
    page.mouse.move(0,0)
    assert tip.count()==0
    rating.focus()
    assert tip.count()==1
    page.keyboard.press('Escape')
    assert tip.count()==0
    assert page.locator('.wp-meter-title').get_attribute('aria-sort')=='descending'
    assert page.locator('.wp-ms:visible').count()==0
    meter=page.locator('.wp-meter').first
    meter.hover()
    assert page.locator('.wp-ms:visible').all_inner_texts()==['100 мс']
    page.mouse.move(0,0)
    assert page.locator('.wp-ms:visible').count()==0
    page.locator('.wp-sort').focus()
    page.keyboard.press('Tab')
    assert page.locator('.wp-ms:visible').all_inner_texts()==['100 мс']
    page.keyboard.press('Escape')
    assert page.locator('.wp-ms:visible').count()==0
    page.locator('.scan-box button.secondary').click()
    page.wait_for_function('calls.slice(-2).join() === "rescan,status"')
    assert flags.count()==5
    page.locator('#tg-tab-2').click()
    page.locator('#tg-delivery summary').click()
    page.locator('#tg-backup+.track').click()
    assert not page.locator('.scan-box').is_visible()
    save.click()
    assert 'Tachyon' in page.locator('.tools .secondary').first.inner_text()
    page.locator('#tg-vpn+.track').click()
    assert not page.locator('.fallback').is_visible()
    save.click()
    assert not page.locator('.fallback').is_visible()
    assert save.is_disabled()
    page.locator('.tools .secondary').first.click()
    assert 'напрямую' in page.locator('.feedback').inner_text()
    page.locator('#tg-vpn+.track').click()
    save.click()
    page.locator('#tg-tab-1').click()
    assert page.locator('.scan-box').is_visible()
    assert page.locator('.tg-node').count()==6
    page.locator('#tg-tab-2').click()
    label=page.locator('#tg-name')
    label.fill(' ')
    save.click()
    assert 'имя' in page.locator('.feedback.bad').inner_text()
    label.fill('Lab 2')
    page.locator('#tg-token').fill('dummy')
    page.locator('#tg-chat').fill('1')
    page.evaluate('window.rejectSave=true')
    save.click()
    assert save.is_enabled() and page.locator('.feedback.bad').is_visible()
    page.evaluate('window.rejectSave=false')
    save.click()
    assert not page.locator('#tg-token').input_value() and not page.locator('#tg-chat').input_value()
    assert page.locator('.router').inner_text()=='Lab 2'
    page.locator('.tools .secondary').first.click()
    page.locator('.tools .secondary').last.click()
    page.locator('button.square').click()
    assert page.evaluate('calls.slice(-3)')==['check','test','status']
    page.on('dialog',lambda dialog:dialog.accept())
    page.locator("#tg-backup+.track").click()
    save.click()
    page.locator("#tg-tab-2").click()
    page.locator('#tg-updates summary').click()
    assert not page.locator('#tg-auto').is_checked()
    page.locator('.addon').click()
    page.wait_for_function("document.querySelector('.addon').innerText.includes('Установить')")
    page.locator("#tg-tab-2").click()
    assert not page.locator('#tg-backup+.track').is_visible()
    page.locator('.module button').first.click()
    page.locator('.addon').click()
    page.wait_for_function("document.querySelector('.addon').innerText.includes('Удалить')")
    page.locator('.inspect').click()
    page.locator('.install').wait_for()
    assert not page.locator('#tg-auto').is_checked()
    page.locator('#tg-auto+.track').click()
    assert page.locator('#tg-auto').is_checked()
    page.locator('#tg-auto+.track').click()
    assert not page.locator('#tg-auto').is_checked()
    for width in [320,360,390,540,680,820,1366]:
        page.set_viewport_size(dict(width=width,height=890))
        for dark in ['true','false']:
            page.evaluate("d=>document.documentElement.dataset.darkmode=d",dark)
            assert page.locator('#tgwan').evaluate('e=>getComputedStyle(e).colorScheme')==('dark' if dark=='true' else 'light')
            for i in [0,1,2]:
                page.locator(f'#tg-tab-{i}').click()
                assert page.locator('#tgwan').evaluate("e=>e.scrollWidth<=e.clientWidth"), (width,dark,i)
    page.evaluate(HARNESS.replace("language:'ru'","language:''"),filedata('wan-telegram.js').decode())
    assert page.locator('.language-start').is_visible()
    page.locator('.lang-opt').last.click()
    assert page.locator('#tgwan').get_attribute('lang')=='en'
    assert page.locator('.language-start').is_hidden()
    assert page.locator('#tg-tab-0').inner_text()=='Overview'
    assert page.locator('#tg-language').inner_text()=='RU'
    page.locator('#tg-tab-2').click()
    alerts=page.locator('#tg-alert-language')
    assert alerts.get_attribute('value')=='ru'
    page.evaluate('window.rejectAlerts=true')
    alerts.click()
    assert alerts.get_attribute('value')=='ru'
    page.evaluate('window.rejectAlerts=false')
    alerts.click()
    assert alerts.get_attribute('value')=='en'
    assert page.evaluate('calls.slice(-2)')==['alert_language','alert_language']
    page.locator('button#tg-language').click()
    assert alerts.get_attribute('value')=='en'
    page.locator('button#tg-language').click()
    assert alerts.get_attribute('value')=='en'
    alerts.click()
    assert page.locator('#tgwan').get_attribute('lang')=='en'
    assert alerts.get_attribute('value')=='ru'
    assert page.evaluate("!calls.includes('test')")
    for width in [320,390,1366]:
        page.set_viewport_size(dict(width=width,height=1000))
        assert page.locator('#tgwan').evaluate("e=>e.scrollWidth<=e.clientWidth"),width
    for i in [0,1,2]:
        page.locator(f'#tg-tab-{i}').click()
        assert page.locator('#tgwan').evaluate(r"""e=>!/[а-яё]/i.test(e.innerText.replaceAll('Русский',''))"""),i
    page.locator('#tg-tab-1').click()
    page.locator('#tg-tab-2').click()
    page.locator('#tg-delivery summary').click()
    page.locator('#tg-name').fill('Edited')
    page.locator('button#tg-language').click()
    assert page.locator('#tg-name').input_value()=='Edited'
    assert page.locator('#tgwan').get_attribute('lang')=='en'
    page.locator('button.ghost').click()
    page.locator('button#tg-language').click()
    assert page.locator('#tg-tab-2').inner_text()=='Настройки'
    assert page.locator('#tg-page-2').is_visible()
    assert page.locator('.logo').evaluate('e=>e.naturalWidth>0')
    for policy,live,dual,mood in [('wan','online',False,'amber'),('wan2','offline',True,'amber'),('offline','offline',True,'red'),('','',True,'normal')]:
        case=HARNESS.replace("policy:'wan'",f"policy:'{policy}'").replace("monitored:true","monitored:"+str(dual).lower())
        case=case.replace("wan:'online'",f"wan:'{live}'").replace('speed:1000','speed:100,previous:1000')
        case=case.replace('events:[]',"""events:[{kind:'sent',text:'<img src=x> test',time:1700000000,up:42,route:'direct'},{kind:'wan2',time:1699999900,up:2,delay:300}]""")
        page.evaluate(case,filedata('wan-telegram.js').decode())
        assert page.locator('.wp-hero').get_attribute('data-mood')==mood
        assert page.locator('.wp-stat').count()==(3 if dual else 2)
        assert page.locator('.wp-message img').count()==0
        assert '<img' in page.locator('.wp-sender').inner_text()
        assert page.locator('.wp-event').count()==2
    # An upgrade can retain the old delivery receipt without its Telegram body.
    for lang,receipt,tip in [('ru','Тест отправлен','не сохранился'),('en','Test sent','unavailable')]:
        case=HARNESS.replace("language:'ru'",f"language:'{lang}'").replace('queued:0', "queued:0,last:{code:200,route:'tachyon',time:1700000000,test:true}")
        page.evaluate(case,filedata('wan-telegram.js').decode())
        assert page.locator('.wp-receipt').inner_text()==receipt
        assert tip in page.locator('.wp-preview').inner_text()
        assert page.locator('.wp-message').count()==0
    page.evaluate(HARNESS.replace("configured:true","configured:false"),filedata('wan-telegram.js').decode())
    assert page.locator('#tg-token').is_visible()
    legacy=HARNESS.replace('samples:i===5','legacy:i===5')
    page.evaluate(legacy,filedata('wan-telegram.js').decode())
    page.locator('#tg-tab-1').click()
    assert page.locator('.wp-stability').count()==0 and page.locator('.tg-node').count()==6
    assert page.locator('.tg-node .sub').first.inner_text()=='Нет данных'
    print('PASS theme, latency tooltips, stability chart, missed samples and legacy lists')
    print("PASS status, downshift, single WAN, timeline, untrusted labels, initial setup")
    print("PASS both languages, first run and unsaved form guard")
    print("PASS offline UI, presets, cancellation, single WAN, switches, fields, errors, RPC count, layout")

def test_incidents(page):
    page.set_default_timeout(3900)
    view=filedata('wan-telegram.js').decode()
    for lang in ['ru','en']:
        h=HARNESS.replace("language:'ru'","language:'"+lang+"'",1)
        h=h.replace('events:[]',"events:[{time:1700000000,up:2,kind:'summary',from:4},{time:1700000000,up:1,kind:'wan2',detail:'PPPoE <test>'}]")
        h=h.replace("state:'ok'","state:'deferred'").replace("busy:false,info:{}","busy:false,info:{result:'rolled_back'}")
        page.evaluate(h,view)
        text=page.locator('.wp-history').inner_text()
        assert 'PPPoE <test>' in text and ('Краткие сбои' if lang=='ru' else 'Brief interruptions') in text
        page.locator('#tg-tab-1').click()
        assert ('отложена' if lang=='ru' else 'postponed') in page.locator('.scan-info').inner_text()
        page.locator('#tg-tab-2').click()
        assert ('версия восстановлена' if lang=='ru' else 'version restored') in page.locator('#tgwan').text_content()
        assert page.locator('#tg-alerts').evaluate('e=>e.open')
        box=page.locator('#tg-summary')
        if not box.count(): raise AssertionError('missing summary control')
        assert not box.is_checked()
        night=page.locator('#tg-night')
        assert not night.is_checked()
        assert ('23:00–08:00 МСК' if lang=='ru' else '23:00–08:00 MSK') in page.locator('#tg-alerts').inner_text()
        page.locator('#tg-night+.track').click()
        assert page.locator('button.primary').is_enabled()
        page.locator('button.ghost').click()
        assert not night.is_checked()
        page.locator('#tg-summary+.track').click()
        page.locator('#tg-night+.track').click()
        page.locator('button.primary').click()
        assert box.is_checked() and night.is_checked() and page.locator('button.primary').is_disabled()
        page.locator('#tg-night+.track').click()
        page.locator('button.primary').click()
        assert not night.is_checked() and box.is_checked() and page.locator('button.primary').is_disabled()
    print('PASS RU/EN diagnostics, deferral, summary and quiet hours toggles, recovery status')

def test_network(page):
    page.set_default_timeout(4000)
    page.route("**/*",lambda req:req.abort())
    for lang,width in [('en',1366),('ru',320),('ru',768)]:
        page.set_viewport_size(dict(width=width,height=920))
        fixture=HARNESS.replace("language:'ru'",f"language:'{lang}'").replace("policy:'wan'", "policy:'wan2'")
        fixture=fixture.replace("wan:'online',primary", "wan:'offline',selected:2,ports:[{speed:1000},{speed:100},{speed:2500}],states:['offline','online','online'],primary")
        page.evaluate(fixture,filedata('wan-telegram.js').decode())
        page.locator('#tg-tab-2').click()
        page.locator('#tg-network summary').click()
        rows=page.locator('.wp-channel')
        assert rows.count()==2 and rows.first.locator('select').input_value()=='0'
        page.locator('.wp-net-foot button').click()
        rows.last.locator('input').nth(0).fill('isp3')
        rows.last.locator('input').nth(1).fill('Satellite')
        rows.last.locator('input').nth(2).fill('eth1')
        rows.first.locator('select').select_option('1000')
        assert page.locator('#tgwan').evaluate('e=>e.scrollWidth<=e.clientWidth+1')
        page.locator('button.primary').click()
        assert rows.count()==3 and rows.first.locator('select').input_value()=='1000'
        assert rows.last.locator('select').input_value()=='0'
        assert 'Satellite' in page.locator('.wp-headline').inner_text()
        assert 'Satellite' in page.locator('.wp-stat.active').inner_text()
        assert page.locator('button.primary').is_disabled()
        rows.last.locator('button').click()
        assert rows.count()==2
        page.locator('button.ghost').click()
        assert rows.count()==3
        page.locator('#tg-mode').select_option('single')
        assert page.locator('.wp-channel:visible').count()==1
    print('PASS network editor, thresholds, three providers, save, reset, single mode, mobile')

if __name__=='__main__':
    with sync_playwright() as pw:
        browser=pw.chromium.launch(headless=True)
        test_incidents(browser.new_page())
        test_network(browser.new_page())
        test_polling(browser.new_page())
        test_intervals(browser.new_page())
        test_clear(browser.new_page())
        test(browser.new_page())
        mobile=browser.new_page(viewport=dict(width=320,height=700),has_touch=True,is_mobile=True)
        mobile.set_default_timeout(5000)
        mobile.set_content('<meta name="viewport" content="width=device-width, initial-scale=1">')
        mobile.route('**/*',lambda req:req.abort())
        mobile.evaluate(HARNESS,filedata('wan-telegram.js').decode())
        mobile.locator('#tg-tab-1').tap()
        assert not mobile.locator('.wp-ms:visible').count()
        mobile.locator('.wp-meter').first.tap()
        assert mobile.locator('.wp-ms:visible').all_inner_texts()==['95 мс']
        mobile.locator('.wp-meter').last.tap()
        assert mobile.locator('.wp-ms:visible').all_inner_texts()==['100 мс']
        mobile.locator('.scan-box .server-title').tap()
        assert not mobile.locator('.wp-ms:visible').count()
        mobile.locator('.wp-stability').last.tap()
        tip=mobile.locator('.wp-samples:visible')
        assert tip.count()==1 and tip.evaluate('e=>e.getBoundingClientRect().left>=0 && e.getBoundingClientRect().right<=innerWidth')
        mobile.locator('.scan-box .server-title').tap()
        assert tip.count()==0
        print('PASS mobile tap and dismiss')
        browser.close()
