// Colours of the modules: the bright one fills a busy tile, the button pair paints the round button.
export const MAC = process.env.PLATFORM === 'mac';   // decided when the interface is built
export const ORDER = ['smart', 'cleanup', 'protection', 'performance', 'apps', 'windows', 'clutter', 'sort', 'lens', 'cloud'].filter((id) => !(MAC && id === 'windows'));
export const BOTTOM = ['tools', 'activity'];
export const SMART = ['cleanup', 'protection', 'performance', 'apps', 'clutter'];
export const MODULE = { merge: 'sort' };   // jobs that belong to the page of another
export const HUE = {
  smart: { hot: '#ff4fe0', btn: ['#e000f5', '#8a00a6'], aura: ['#ff3d2e', '#7a4dff', '#2f63ff', '#c8a400', '#ff3da8'], text: '#e7b8ff' },
  cleanup: { hot: '#5dff8f', btn: ['#33d152', '#0a7a26'], aura: ['#d4ff3d', '#1ee07a', '#00c2a8', '#9bd400', '#5dff8f'], text: '#c9f5c0' },
  protection: { hot: '#ff43c8', btn: ['#ff2fb3', '#a30070'], aura: ['#ff3d6e', '#b44dff', '#ff7a2e', '#ff3dd6', '#7a2fff'], text: '#ffc4ea' },
  performance: { hot: '#ffab4a', btn: ['#ff8a1f', '#c43c00'], aura: ['#ffd23d', '#ff4d2e', '#ff2e7a', '#ffb000', '#ff7a2e'], text: '#ffdcb8' },
  apps: { hot: '#58b2ff', btn: ['#2f8bff', '#0a3ec2'], aura: ['#3dd6ff', '#7a4dff', '#2f63ff', '#00c2ff', '#b44dff'], text: '#c4e0ff' },
  clutter: { hot: '#57ffc4', btn: ['#1fd1ac', '#057a6c'], aura: ['#3dffd0', '#2fa8ff', '#8fff5a', '#00d6b4', '#2ee6ff'], text: '#bff5ea' },
  lens: { hot: '#b06bff', btn: ['#9a4dff', '#4a12b8'], aura: ['#ff4dd2', '#4d6bff', '#b04dff', '#2fd0ff', '#ff5ac8'], text: '#dccbff' },
  cloud: { hot: '#7fd0ff', btn: ['#4db4ff', '#1560c4'], aura: ['#9be7ff', '#4d7bff', '#6affea', '#2f9bff', '#c4a4ff'], text: '#d3ecff' },
  sort: { hot: '#ffd24a', btn: ['#ffb51f', '#b35c00'], aura: ['#fff07a', '#ff8a2e', '#ffd23d', '#ff5ea8', '#ffb000'], text: '#ffeec2' },
  windows: { hot: '#4fe3ff', btn: ['#17b8e0', '#04607f'], aura: ['#7af0ff', '#2f8bff', '#3dffd0', '#00c2ff', '#8f7aff'], text: '#c6f3ff' },
  tools: { hot: '#b9a4ff', btn: ['#9a7bff', '#4a2ab8'], aura: ['#ff7ad6', '#4d7bff', '#b04dff', '#2fd0ff', '#ff9a5a'], text: '#ddd2ff' },
  activity: { hot: '#a9b6ff', btn: ['#7b8bff', '#2f3cb8'], aura: ['#7ae0ff', '#4d6bff', '#b04dff', '#2fd0ff', '#ff7ad6'], text: '#d6dcff' },
};
