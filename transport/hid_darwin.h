#include <stdint.h>
#include <stddef.h>

typedef struct DialHID DialHID;
DialHID *dial_hid_open(int usage_page, uintptr_t handle, char *err, size_t size);
int dial_hid_send(DialHID *hid, const unsigned char *frame);
void dial_hid_poll(void);
void dial_hid_close(DialHID *hid);
int dial_hid_access(void);

void *dial_gatt_open(uintptr_t handle, char *err, size_t size);
int dial_gatt_send(void *gatt, const unsigned char *frame, char *err, size_t size);
void dial_gatt_close(void *gatt);

extern void dialReport(uintptr_t handle, uint32_t id, void *data, int size);
extern void dialError(uintptr_t handle, char *message);
