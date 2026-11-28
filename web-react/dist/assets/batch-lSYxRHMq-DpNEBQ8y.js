import{a as e}from"./index-D9KiynVx.js";var t=[`#version 300 es
precision highp float;
layout(location=0) in vec4 rect;
layout(location=1) in vec4 shape;
uniform vec2 size;
uniform int full;
out vec2 uv;
out vec2 point;
flat out vec4 box;
flat out vec4 lens;
void main() {
  vec2 corners[6] = vec2[6](vec2(0,0),vec2(1,0),vec2(0,1),vec2(0,1),vec2(1,0),vec2(1,1));
  vec2 corner=corners[gl_VertexID];
  point=full==1 ? corner*size : rect.xy+corner*rect.zw;
  uv=vec2(point.x/size.x,1.-point.y/size.y);
  box=rect; lens=shape;
  gl_Position=vec4(point.x/size.x*2.-1.,1.-point.y/size.y*2.,0,1);
}
`,`#version 300 es
precision highp float;
uniform sampler2D source;
uniform vec2 stepSize;
uniform float sigma;
in vec2 uv;
out vec4 color;
void main() {
  vec4 sum=vec4(0); float total=0.;
  for(int i=-72;i<=72;i++) {
    if(abs(float(i))>ceil(sigma*3.)) continue;
    float weight=exp(-float(i*i)/(2.*sigma*sigma));
    sum+=texture(source,uv+float(i)*stepSize)*weight; total+=weight;
  }
  color=sum/total;
}
`,`#version 300 es
// Ports packages/glass/src/{refraction,apple-material}.ts and materialContours.
// Retained adaptation: see NOTICE.md and the repository's THIRD_PARTY_NOTICES.md.
precision highp float;
uniform sampler2D source;
uniform vec2 size;
uniform vec4 material;
uniform int paintRim;
in vec2 uv;
in vec2 point;
flat in vec4 box;
flat in vec4 lens;
out vec4 color;
/* material-tone */
vec3 paint(vec3 c) {
  float amount=clamp((min(box.z,box.w)/material.w-60.)/60.,0.,1.);
  return calibratedTone(c,amount,0.,material.y);
}
float tail(float distance,float sigma) {
  float x=distance/(sqrt(2.)*sigma),t=1./(1.+.3275911*x);
  return (((((1.061405429*t-1.453152027)*t+1.421413741)*t-.284496736)*t+.254829592)*t)*exp(-x*x);
}
float signedDistance(vec2 p,float shift,float spread) {
  float r=max(0.,lens.x+spread);
  vec2 q=abs(p-vec2(shift,0))-(box.zw*.5+spread-r);
  return length(max(q,0.))+min(max(q.x,q.y),0.)-r;
}
float coverage(float d) { return clamp(.5-d*2./material.w,0.,1.); }
float contour(vec2 p) {
  float dpr=material.w;
  float outsideInner=1.-coverage(signedDistance(p,0.,-.5*dpr));
  float centre=coverage(signedDistance(p,0.,0.))*outsideInner;
  float left=coverage(signedDistance(p,-1.25*dpr,-.75*dpr))*outsideInner;
  float right=coverage(signedDistance(p,1.25*dpr,-.75*dpr))*outsideInner;
  return floor(255.*max(0.,1.-(centre+left+right)*(1.-166./255.))+.5)/255.;
}
float shade(float y,float height) {
  if(material.z>=2.) return 0.;
  bool dark=material.y==1., panel=material.z==1.;
  float peak=panel ? 0. : (dark ? 6.5 : 8.)/255.;
  float shadow=peak*exp(-pow((y/height-.2)/.3,2.));
  float reflection=panel&&dark
    ? (9.6*tail(y,2.6)+14.2*tail(height-y,5.9))/255.
    : (dark ? 26. : 40.)/255.*exp(-(height-y)/(10./3.));
  return floor(255.*(.5-shadow+reflection)+.5)/255.-.5;
}
void main() {
  float dpr=material.w;
  vec2 p=point-box.xy-box.zw*.5;
  vec2 q=abs(p)-(box.zw*.5-lens.x);
  vec2 outside=max(q,0.); float lengthOut=length(outside);
  float inside=lens.x-(lengthOut+min(max(q.x,q.y),0.));
  vec2 normal=lengthOut>0. ? outside/lengthOut*sign(p) : (q.x>q.y ? vec2(sign(p.x),0) : vec2(0,sign(p.y)));
  float shift=0.;
  if(inside>=0. && inside<lens.y) {
    float t=max(.001,inside/lens.y);
    float surface=pow(1.-pow(1.-t,4.),.25);
    float incident=atan(pow(1.-t,3.)/pow(surface,3.));
    shift=tan(incident-asin(sin(incident)/1.5))*(lens.z+surface*lens.y)*lens.w;
  }
  vec2 displacement=-normal*shift/size*vec2(1,-1);
  vec3 c=vec3(texture(source,uv+displacement*1.02).r,texture(source,uv+displacement).g,texture(source,uv+displacement*.98).b);
  if(material.y==1. && material.z<2.) c=max(c+contour(p)-1.,0.);
  c=clamp(paint(c)+shade((point.y-box.y)/dpr,box.w/dpr),0.,1.);
  float distance=inside/dpr;
  float glint=pow(max(-normal.y,0.),5.), reflected=pow(max(normal.y,0.),5.);
  float rim=exp(-pow((distance-.5)/.38,2.));
  float bloom=exp(-pow(distance/.22,2.));
  float alphaLight=clamp((rim*(.015+.25*glint+.05*reflected)+bloom*.02*glint)*.8,0.,1.);
  if(paintRim!=0) c=mix(c,vec3(1),alphaLight);
  color=vec4(c,clamp(inside+.5,0.,1.));
}
`],n=class{gl;width;height;revision;count=0;programs=[];vao=null;buffer=null;frames=[];textures=[];constructor(n,r){if(r.length!==4||!r.every(Number.isFinite)||r[3]<=0)throw Error(`Material requires version, appearance, profile and positive DPR`);let i=n.getContext(`webgl2`);if(!i)throw Error(`WebGL2 unavailable`);this.gl=i,this.width=n.width,this.height=n.height,this.revision=-1;let a=i.getParameter(i.MAX_TEXTURE_SIZE);if(!this.width||!this.height||this.width>a||this.height>a)throw Error(`Canvas exceeds device dimensions`);try{for(let n of t.slice(1)){let a=[],o=i.createProgram();if(!o)throw Error(`Program allocation failed`);this.programs.push({program:o,full:null,step:null});try{for(let[r,s]of[[i.VERTEX_SHADER,t[0]],[i.FRAGMENT_SHADER,n]]){let t=i.createShader(r);if(!t)throw Error(`Shader allocation failed`);if(a.push(t),i.shaderSource(t,s.replace(`/* material-tone */`,e(`glsl`))),i.compileShader(t),!i.getShaderParameter(t,i.COMPILE_STATUS))throw Error(i.getShaderInfoLog(t)??`Shader compilation failed`);i.attachShader(o,t)}if(i.linkProgram(o),!i.getProgramParameter(o,i.LINK_STATUS))throw Error(i.getProgramInfoLog(o)??`Program link failed`)}finally{for(let e of a)i.deleteShader(e)}let s=e=>i.getUniformLocation(o,e);i.useProgram(o),i.uniform2f(s(`size`),this.width,this.height),i.uniform1i(s(`source`),0),i.uniform1i(s(`paintRim`),1);let c=r[0]===26?r[2]?6:3.5:15.3;i.uniform1f(s(`sigma`),c*r[3]),i.uniform4fv(s(`material`),r),Object.assign(this.programs.at(-1),{full:s(`full`),step:s(`stepSize`)})}if(this.vao=i.createVertexArray(),i.bindVertexArray(this.vao),this.buffer=i.createBuffer(),!this.vao||!this.buffer)throw Error(`Vertex allocation failed`);i.bindBuffer(i.ARRAY_BUFFER,this.buffer),i.bufferData(i.ARRAY_BUFFER,32e3,i.DYNAMIC_DRAW);for(let e=0;e<2;e++)i.enableVertexAttribArray(e),i.vertexAttribPointer(e,4,i.FLOAT,!1,32,e*16),i.vertexAttribDivisor(e,1);for(let e=0;e<3;e++){let t=i.createTexture();if(!t)throw Error(`Texture allocation failed`);this.textures.push(t),i.bindTexture(i.TEXTURE_2D,t);for(let[e,t]of[[i.TEXTURE_MIN_FILTER,i.LINEAR],[i.TEXTURE_MAG_FILTER,i.LINEAR],[i.TEXTURE_WRAP_S,i.CLAMP_TO_EDGE],[i.TEXTURE_WRAP_T,i.CLAMP_TO_EDGE]])i.texParameteri(i.TEXTURE_2D,e,t);if(i.texImage2D(i.TEXTURE_2D,0,i.RGBA8,this.width,this.height,0,i.RGBA,i.UNSIGNED_BYTE,null),e){let e=i.createFramebuffer();if(!e)throw Error(`Framebuffer allocation failed`);if(this.frames.push(e),i.bindFramebuffer(i.FRAMEBUFFER,e),i.framebufferTexture2D(i.FRAMEBUFFER,i.COLOR_ATTACHMENT0,i.TEXTURE_2D,t,0),i.checkFramebufferStatus(i.FRAMEBUFFER)!==i.FRAMEBUFFER_COMPLETE)throw Error(`Incomplete framebuffer`)}}i.pixelStorei(i.UNPACK_FLIP_Y_WEBGL,!0),i.viewport(0,0,this.width,this.height)}catch(e){throw this.free(),e}}set_lenses(e){if(!e.length||e.length%8||e.length>8e3||!e.every(Number.isFinite))throw Error(`Invalid lens records`);for(let t=0;t<e.length;t+=8)if([2,3,4,5].some(n=>e[t+n]<=0))throw Error(`Lens dimensions, radius and bezel must be positive`);this.count=e.length/8,this.gl.bindBuffer(this.gl.ARRAY_BUFFER,this.buffer),this.gl.bufferSubData(this.gl.ARRAY_BUFFER,0,e)}render_canvas(e,t){this.render(e,t)}render(e,t){let n=this.gl;if(this.revision!==t){n.bindTexture(n.TEXTURE_2D,this.textures[0]),n.texSubImage2D(n.TEXTURE_2D,0,0,0,n.RGBA,n.UNSIGNED_BYTE,e),n.disable(n.BLEND);let r=this.programs[0];n.useProgram(r.program),n.uniform1i(r.full,1);for(let e=0;e<2;e++)n.bindFramebuffer(n.FRAMEBUFFER,this.frames[e]),n.bindTexture(n.TEXTURE_2D,this.textures[e]),n.uniform2f(r.step,e===0?1/this.width:0,e===1?1/this.height:0),n.drawArrays(n.TRIANGLES,0,6);this.revision=t}n.bindFramebuffer(n.FRAMEBUFFER,null),n.clearColor(0,0,0,0),n.clear(n.COLOR_BUFFER_BIT),n.enable(n.BLEND),n.blendFuncSeparate(n.SRC_ALPHA,n.ONE_MINUS_SRC_ALPHA,n.ONE,n.ONE_MINUS_SRC_ALPHA);let r=this.programs[1];n.useProgram(r.program),n.uniform1i(r.full,0),n.bindTexture(n.TEXTURE_2D,this.textures[2]),n.drawArraysInstanced(n.TRIANGLES,0,6,this.count),n.flush()}set_rim(e){let t=this.gl,n=this.programs[1];t.useProgram(n.program),t.uniform1i(t.getUniformLocation(n.program,`paintRim`),Number(e))}is_context_lost(){return this.gl.isContextLost()}free(){let e=this.gl;for(let t of this.textures)e.deleteTexture(t);for(let t of this.frames)e.deleteFramebuffer(t);for(let{program:t}of this.programs)e.deleteProgram(t);e.deleteBuffer(this.buffer),e.deleteVertexArray(this.vao)}};async function r(e,t,r){let{width:i,height:a,margin:o,dpr:s,count:c}=e,l=Math.min(10,c),u=Math.ceil(c/l),d=i+o*2+2,f=a+o*2+2,p=document.createElement(`canvas`);if(p.width=l*d*s,p.height=u*f*s,p.width*p.height*16>134217728)throw Error(`Shared core exceeds its resource budget`);let m=new n(p,new Float32Array([27,Number(t.mode===`dark`),Number(t.profile===`medium`)+(t.foreground?2:0),s]));m.set_rim(!1),p.addEventListener(`webglcontextlost`,r);let h=0;return{paint(e,n){if(m.is_context_lost())throw Error(`Shared core context lost`);if(!(`canvas`in e.pixels))throw Error(`Analytic core requires opaque captured input`);let r=e.indices.flatMap((n,r)=>[r%e.columns*d+o,Math.floor(r/e.columns)*f+o,i,a,t.radius,t.bezel,t.thickness].map(e=>e*s).concat(t.level));m.set_lenses(new Float32Array(r)),m.render_canvas(e.pixels.canvas,++h),e.indices.forEach((t,r)=>{let c=n[t];c&&(c.clearRect(0,0,i*s,a*s),c.drawImage(p,(r%e.columns*d+o)*s,(Math.floor(r/e.columns)*f+o)*s,i*s,a*s,0,0,i*s,a*s))})},dispose(){p.removeEventListener(`webglcontextlost`,r),m.free(),p.width=p.height=1}}}export{r as createCoreBatch};