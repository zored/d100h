#include <IOKit/hid/IOHIDManager.h>
#include <stdio.h>
#include <unistd.h>
static IOHIDDeviceRef dev; static uint8_t buf[256];
static void in(void*c,IOReturn r,void*s,IOHIDReportType t,uint32_t id,uint8_t*rep,CFIndex len){printf("in id=%02x:",id);for(int i=0;i<len&&i<16;i++)printf(" %02x",rep[i]);printf("\n");fflush(stdout);}
static int hex(const char*h,uint8_t*o){int n=0;while(h[0]&&h[1]&&n<64){sscanf(h,"%2hhx",&o[n++]);h+=2;}return n;}
int main(int argc,char**argv){
  IOHIDManagerRef m=IOHIDManagerCreate(NULL,0); int v=0xfff1,p=0x82;
  const void*k[]={CFSTR(kIOHIDVendorIDKey),CFSTR(kIOHIDProductIDKey)}; const void*vals[]={CFNumberCreate(NULL,kCFNumberIntType,&v),CFNumberCreate(NULL,kCFNumberIntType,&p)};
  IOHIDManagerSetDeviceMatching(m,CFDictionaryCreate(NULL,k,vals,2,&kCFTypeDictionaryKeyCallBacks,&kCFTypeDictionaryValueCallBacks));
  IOHIDManagerOpen(m,0); CFSetRef s=IOHIDManagerCopyDevices(m); if(!s||!CFSetGetCount(s)){printf("no dial\n");return 1;}
  CFSetGetValues(s,(const void**)&dev);
  IOHIDDeviceRegisterInputReportCallback(dev,buf,sizeof buf,in,NULL); IOHIDDeviceScheduleWithRunLoop(dev,CFRunLoopGetCurrent(),kCFRunLoopDefaultMode);
  uint8_t ka[64]; hex(argv[1],ka);
  for(int i=2;i<argc;i++){
    for(int j=0;j<2;j++){IOHIDDeviceSetReport(dev,kIOHIDReportTypeOutput,0xFB,ka,64); CFRunLoopRunInMode(kCFRunLoopDefaultMode,0.5,false);}
    uint8_t f[64]; hex(argv[i],f); IOReturn r=IOHIDDeviceSetReport(dev,kIOHIDReportTypeOutput,0xFB,f,64);
    printf("cmd %d -> 0x%x\n",i-1,r); fflush(stdout);
    for(int j=0;j<2;j++){IOHIDDeviceSetReport(dev,kIOHIDReportTypeOutput,0xFB,ka,64); CFRunLoopRunInMode(kCFRunLoopDefaultMode,1.0,false);}
  } return 0;}
