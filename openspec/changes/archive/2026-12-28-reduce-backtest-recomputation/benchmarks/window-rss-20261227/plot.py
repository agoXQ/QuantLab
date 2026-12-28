"""Draw the observed timeline and the independent reachability experiment on separate axes."""
from pathlib import Path
from matplotlib import use
use('Agg')
from matplotlib import pyplot as plt
from matplotlib import font_manager
import csv,json
from marks import load,M
import numpy as np
from statistics import median
font = font_manager.FontProperties(fname='/System/Library/Fonts/Hiragino Sans GB.ttc')
plt.rcParams.update({'axes.unicode_minus':False,'font.size':11,'text.color':'#142d43','axes.edgecolor':'#d9e5ed','axes.linewidth':.65,'xtick.color':'#486175','ytick.color':'#486175'})
def label(a,x,y,text,size=11,**kw):
    a.text(x,y,text,fontsize=size,fontproperties=font,**kw)
def base(a):
    a.spines[['left','top','right']].set_visible(False)
    a.tick_params(axis='both',length=0,pad=7)
    a.grid(True,axis='y',color='#e4ebf1',lw=.75)
    a.set_axisbelow(True)
f=plt.figure(figsize=(12,8.5),facecolor='white')
a=f.add_axes([.09,.6,.86,.24])
b=f.add_axes([.09,.158,.86,.238])
for ax in (a,b):base(ax)
blue='#154e87'; green='#027763'; red='#b73235'
label(f,.047,.943,'研究回测的内存峰值出现在什么时候？',22)
label(f,.047,.889,'01   原超线轮     |     从预检就绪开始计时，进程 RSS 以 MiB 计',13,color=blue)
curve=list(csv.DictReader(open('incident.csv')))
x=[float(q['since_ready_s']) for q in curve]; y=[float(q['rss_mib']) for q in curve]
limit=328.609375*1.05
a.set_ylim(270,373);a.set_xlim(.65,7.42)
a.plot(x,y,color=blue,lw=2.2)
a.axhline(limit,lw=1.1,ls='--',color=red)
a.axvspan(2.4071,7.02666,color=red,alpha=.055)
label(a,.71,350.3,'上限 345.04',11,color=red)
a.scatter([x[y.index(max(y))]],[max(y)],s=30,color=red,zorder=3)
label(a,6.68,357.6,'最高 349.44',11,color=red,ha='right')
label(a,2.59,319,'首次越线约在第 2.41 秒',12,color=red)
label(a,2.59,303,'之后约 4.62 秒连续高于上限',11,color='#475d70')
a.set_yticks([280,300,320,340,360])
label(a,.99,-.24,'预检就绪后的秒数',10,transform=a.transAxes,ha='right')
label(f,.047,.455,'02   独立取样     |     第 7 窗各阶段强制回收后的存活堆，单位 MiB',13,color=blue)
sel=['beforeLoad','loaded','indexed','played','tailHalf','tailEnd','afterTail']
names=['加载前','本窗读完','拼接及建索引','日内执行后','历史复制一半','历史复制尾声','函数返回后']
def labelvals(folder):
    points={r['phase']:r['live']/M for r in load(folder) if r['window']==7 and r['event']=='forced'}
    return [points[q] for q in sel]
pos=np.arange(len(sel))
for off,folder,c in [(-.185,'live1',blue),(.185,'live2',green)]:
    z=labelvals(folder)
    b.bar(pos+off,z,.342,color=c)
    for x1,y1 in zip(pos+off,z):
        label(b,x1,y1+4,f'{y1:.1f}',10,ha='center',color=c)
b.set_xticks(pos,names,fontproperties=font);b.set_ylim(0,181);b.set_xlim(-.6,6.6);b.set_yticks([0,40,80,120,160])
label(f,.712,.455,'■  当前版',11,color=blue)
label(f,.82,.455,'■  组合试验',11,color=green)
label(f,.047,.065,'上图截取预检就绪后 0.65 秒起的曲线。下图用于区分存活对象，未计入正常运行峰值。',10,color='#486175')
label(f,.047,.035,'5,000 只合成股票 · 1,304 个模拟交易日 · 按日期布局 · 研究单项冷态',10,color='#486175')
f.savefig("window-rss.png",dpi=145)
