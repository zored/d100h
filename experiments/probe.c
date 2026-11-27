#include <IOKit/hid/IOHIDManager.h>
#include <IOKit/hidsystem/IOHIDLib.h>
#include <stdio.h>
static uint8_t ka[64]={0x24,0x56,0x9e,0xf2,0x28,0xe1,0x45,0xa1,0x38,0x90,0xc4,0x99,0xa3,0x60,0xaa,0xad};
static uint8_t buf[256];
static IOHIDDeviceRef dev;
static void in(void*c,IOReturn r,void*s,IOHIDReportType t,uint32_t id,uint8_t*rep,CFIndex len){
  printf("in id=%02x len=%ld:",id,len); for(int i=0;i<len&&i<16;i++)printf(" %02x",rep[i]); printf("\n"); fflush(stdout);}
static void tick(CFRunLoopTimerRef t,void*i){ IOReturn r=IOHIDDeviceSetReport(dev,kIOHIDReportTypeOutput,0xFB,ka,64); printf("ka -> 0x%x\n",r); uint8_t g[65]; CFIndex gl=65; IOReturn gr=IOHIDDeviceGetReport(dev,kIOHIDReportTypeInput,0xFB,g,&gl); printf("get 0x%x len %ld:",gr,gl); for(int j=0;j<gl&&j<16;j++)printf(" %02x",g[j]); printf("\n"); fflush(stdout);}
int main(int argc,char**argv){
  printf("listen access %d (0 granted,1 denied,2 unknown)\n",IOHIDCheckAccess(kIOHIDRequestTypeListenEvent)); IOHIDManagerRef m=IOHIDManagerCreate(NULL,0);
  int v=0xfff1,p=0x82; CFNumberRef vn=CFNumberCreate(NULL,kCFNumberIntType,&v),pn=CFNumberCreate(NULL,kCFNumberIntType,&p);
  const void*k[]={CFSTR(kIOHIDVendorIDKey),CFSTR(kIOHIDProductIDKey)}; const void*vals[]={vn,pn};
  IOHIDManagerSetDeviceMatching(m,CFDictionaryCreate(NULL,k,vals,2,&kCFTypeDictionaryKeyCallBacks,&kCFTypeDictionaryValueCallBacks));
  IOReturn r=IOHIDManagerOpen(m,0); printf("mgr open 0x%x\n",r);
  CFSetRef s=IOHIDManagerCopyDevices(m); if(!s){printf("no devices\n");return 1;}
  CFIndex n=CFSetGetCount(s); printf("devices %ld\n",n); const void*ds[8]; CFSetGetValues(s,ds);
  for(int i=0;i<n;i++){ IOHIDDeviceRef d=(IOHIDDeviceRef)ds[i];
    CFNumberRef up=IOHIDDeviceGetProperty(d,CFSTR(kIOHIDPrimaryUsagePageKey)); int u=0; if(up)CFNumberGetValue(up,kCFNumberIntType,&u);
    CFNumberRef mo=IOHIDDeviceGetProperty(d,CFSTR(kIOHIDMaxOutputReportSizeKey)); int o=0; if(mo)CFNumberGetValue(mo,kCFNumberIntType,&o);
    CFNumberRef mi=IOHIDDeviceGetProperty(d,CFSTR(kIOHIDMaxInputReportSizeKey)); int ii=0; if(mi)CFNumberGetValue(mi,kCFNumberIntType,&ii); printf("maxIn=%d ",ii); printf("dev %d usagePage=0x%x maxOut=%d\n",i,u,o); if(o>=64) dev=d; }
  if(!dev){printf("no output-capable dev\n");return 1;}
  IOHIDDeviceRegisterInputReportCallback(dev,buf,sizeof buf,in,NULL);
  IOHIDDeviceScheduleWithRunLoop(dev,CFRunLoopGetCurrent(),kCFRunLoopDefaultMode);
  CFRunLoopAddTimer(CFRunLoopGetCurrent(),CFRunLoopTimerCreate(NULL,CFAbsoluteTimeGetCurrent(),1.02,0,0,tick,NULL),kCFRunLoopDefaultMode);
  CFRunLoopRunInMode(kCFRunLoopDefaultMode,atof(argv[1]),false); return 0;}
